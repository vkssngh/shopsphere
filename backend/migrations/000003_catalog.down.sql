BEGIN;

-- Children first, because of the foreign keys. All rows are lost.
DROP TABLE product_images;
DROP TABLE skus;
DROP TABLE products;
DROP TABLE tax_rates;
DROP TABLE tax_classes;
DROP TABLE categories;

COMMIT;
