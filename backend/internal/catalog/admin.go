package catalog

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

// MaxPricePaise is the price ceiling of one SKU (AD-19).
const MaxPricePaise = 1_000_000_000

var (
	ErrSKUNotFound = errors.New("sku not found")
	ErrDuplicate   = errors.New("slug or code is already used")
)

// InvalidError says which rule the input broke. Its text is safe to show.
type InvalidError string

func (e InvalidError) Error() string { return string(e) }

// NewProduct is what an admin gives to create a product.
type NewProduct struct {
	Name        string
	Slug        string // part of the URL; cannot be changed later
	Brand       string
	Description string
	Category    string // slug
	TaxClass    string // name
}

// ProductChange changes a product. A nil field stays as it is.
type ProductChange struct {
	Name        *string
	Brand       *string
	Description *string
	Category    *string // slug
	IsActive    *bool
}

// NewSKU is what an admin gives to add a SKU.
type NewSKU struct {
	Code       string
	Name       string
	PricePaise int64
}

// SKUChange changes a SKU. A nil field stays as it is.
type SKUChange struct {
	Name       *string
	PricePaise *int64
	IsActive   *bool
}

// AdminProduct is a product as the admin sees it, hidden things included.
type AdminProduct struct {
	ID          string
	Name        string
	Slug        string
	Brand       string
	Description string
	Category    string // slug
	TaxClass    string
	IsActive    bool
	SKUs        []AdminSKU
}

// AdminSKU is a SKU with its stock. The store fills the fields in this order.
type AdminSKU struct {
	ID         string
	Code       string
	Name       string
	PricePaise int64
	IsActive   bool
	OnHand     int
	Reserved   int
}

// AdminStore writes the catalog. PostgresStore is the real one.
type AdminStore interface {
	AdminProduct(ctx context.Context, id string) (AdminProduct, error)
	CreateProduct(ctx context.Context, p NewProduct) (string, error)
	UpdateProduct(ctx context.Context, id string, c ProductChange) error
	// CreateSKU also creates its stock row, with nothing in stock.
	CreateSKU(ctx context.Context, productID string, k NewSKU) error
	// UpdateSKU returns the ID of the SKU's product.
	UpdateSKU(ctx context.Context, skuID string, c SKUChange) (string, error)
}

// Admin holds the rules for managing the catalog. Checking that the caller is
// an admin is the job of the HTTP layer.
type Admin struct{ store AdminStore }

// NewAdmin returns an Admin that writes to store.
func NewAdmin(store AdminStore) *Admin { return &Admin{store: store} }

// Product returns one product by ID, also when it is hidden.
func (a *Admin) Product(ctx context.Context, id string) (AdminProduct, error) {
	if !uuidPattern.MatchString(id) {
		return AdminProduct{}, ErrProductNotFound
	}
	return a.store.AdminProduct(ctx, id)
}

// CreateProduct adds a product. It stays invisible until it has an active SKU.
func (a *Admin) CreateProduct(ctx context.Context, p NewProduct) (AdminProduct, error) {
	p.Name, p.Brand = strings.TrimSpace(p.Name), strings.TrimSpace(p.Brand)
	if len(p.Slug) > 100 || !slugPattern.MatchString(p.Slug) {
		return AdminProduct{}, InvalidError("slug: lowercase letters, digits and single hyphens, at most 100")
	}
	if err := errors.Join(
		checkText("name", p.Name, 1, 200),
		checkText("brand", p.Brand, 0, 100),
		checkText("description", p.Description, 0, 5000),
		checkText("category", p.Category, 1, 100),
		checkText("tax_class", p.TaxClass, 1, 100),
	); err != nil {
		return AdminProduct{}, InvalidError(err.Error())
	}
	id, err := a.store.CreateProduct(ctx, p)
	if err != nil {
		return AdminProduct{}, err
	}
	return a.store.AdminProduct(ctx, id)
}

// UpdateProduct changes the given fields of a product.
func (a *Admin) UpdateProduct(ctx context.Context, id string, c ProductChange) (AdminProduct, error) {
	if !uuidPattern.MatchString(id) {
		return AdminProduct{}, ErrProductNotFound
	}
	trim(c.Name)
	trim(c.Brand)
	if err := errors.Join(
		checkOptional("name", c.Name, 1, 200),
		checkOptional("brand", c.Brand, 0, 100),
		checkOptional("description", c.Description, 0, 5000),
		checkOptional("category", c.Category, 1, 100),
	); err != nil {
		return AdminProduct{}, InvalidError(err.Error())
	}
	if err := a.store.UpdateProduct(ctx, id, c); err != nil {
		return AdminProduct{}, err
	}
	return a.store.AdminProduct(ctx, id)
}

// CreateSKU adds a SKU to a product.
func (a *Admin) CreateSKU(ctx context.Context, productID string, k NewSKU) (AdminProduct, error) {
	if !uuidPattern.MatchString(productID) {
		return AdminProduct{}, ErrProductNotFound
	}
	k.Code, k.Name = strings.TrimSpace(k.Code), strings.TrimSpace(k.Name)
	if err := errors.Join(
		checkText("code", k.Code, 1, 64),
		checkText("name", k.Name, 1, 100),
		checkPrice(&k.PricePaise),
	); err != nil {
		return AdminProduct{}, InvalidError(err.Error())
	}
	if err := a.store.CreateSKU(ctx, productID, k); err != nil {
		return AdminProduct{}, err
	}
	return a.store.AdminProduct(ctx, productID)
}

// UpdateSKU changes the given fields of a SKU.
func (a *Admin) UpdateSKU(ctx context.Context, skuID string, c SKUChange) (AdminProduct, error) {
	if !uuidPattern.MatchString(skuID) {
		return AdminProduct{}, ErrSKUNotFound
	}
	trim(c.Name)
	if err := errors.Join(checkOptional("name", c.Name, 1, 100), checkPrice(c.PricePaise)); err != nil {
		return AdminProduct{}, InvalidError(err.Error())
	}
	productID, err := a.store.UpdateSKU(ctx, skuID, c)
	if err != nil {
		return AdminProduct{}, err
	}
	return a.store.AdminProduct(ctx, productID)
}

func trim(s *string) {
	if s != nil {
		*s = strings.TrimSpace(*s)
	}
}

func checkText(field, value string, least, most int) error {
	n := utf8.RuneCountInString(value)
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) || n < least || n > most {
		return InvalidError(field + ": invalid length or characters")
	}
	return nil
}

func checkOptional(field string, value *string, least, most int) error {
	if value == nil {
		return nil
	}
	return checkText(field, *value, least, most)
}

func checkPrice(paise *int64) error {
	if paise != nil && (*paise < 1 || *paise > MaxPricePaise) {
		return InvalidError("price_paise: must be from 1 to 1000000000")
	}
	return nil
}
