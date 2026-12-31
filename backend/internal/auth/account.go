package auth

import (
	"context"
	"errors"
)

// ErrWrongPassword is returned when the current password does not match.
var ErrWrongPassword = errors.New("current password is wrong")

// Authenticate checks an access token. It does not use the database.
func (s *Service) Authenticate(accessToken string) (Claims, error) {
	return s.tokens.Verify(accessToken)
}

// Me returns the account as it is in the database now.
func (s *Service) Me(ctx context.Context, userID string) (User, error) {
	found, err := s.activeUser(ctx, userID)
	return found.User, err
}

// ChangePassword saves a new password and logs the user out everywhere.
func (s *Service) ChangePassword(ctx context.Context, userID, current, next string) error {
	if !validPassword(next) {
		return ErrInvalidPassword
	}
	found, err := s.activeUser(ctx, userID)
	if err != nil {
		return err
	}
	if len(current) > maxPasswordLength*4 {
		return ErrWrongPassword
	}
	ok, err := s.checkPassword(ctx, current, found.PasswordHash)
	if err != nil {
		return err
	}
	if !ok {
		return ErrWrongPassword
	}
	hash, err := s.newHash(ctx, next)
	if err != nil {
		return err
	}
	return s.store.SetPassword(ctx, userID, found.PasswordHash, hash)
}

// LogoutAll ends every login of the user, on every device.
func (s *Service) LogoutAll(ctx context.Context, userID string) error {
	return s.store.RevokeAll(ctx, userID)
}

// activeUser refuses accounts that were deleted or disabled after their token
// was issued.
func (s *Service) activeUser(ctx context.Context, userID string) (Credentials, error) {
	found, err := s.store.FindByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) || (err == nil && found.Disabled) {
		return Credentials{}, ErrSessionInvalid
	}
	return found, err
}
