package repositories

import (
	"context"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/google/uuid"
)

// TemplateRepository loads and persists entities.Template and entities.BrandSignature.
type TemplateRepository interface {
	// Store a new entities.Template.
	Store(ctx context.Context, template *entities.Template) error

	// Update an existing entities.Template.
	Update(ctx context.Context, template *entities.Template) error

	// Load a template by ID for a user.
	Load(ctx context.Context, userID entities.UserID, templateID uuid.UUID) (*entities.Template, error)

	// Index returns all the user's templates ordered by name.
	Index(ctx context.Context, userID entities.UserID) ([]*entities.Template, error)

	// Delete a template by ID for a user.
	Delete(ctx context.Context, userID entities.UserID, templateID uuid.UUID) error

	// Signatures returns the user's brand signatures ordered by brand.
	Signatures(ctx context.Context, userID entities.UserID) ([]*entities.BrandSignature, error)

	// ReplaceSignatures replaces all of the user's brand signatures.
	ReplaceSignatures(ctx context.Context, userID entities.UserID, signatures []*entities.BrandSignature) error

	// DeleteAllForUser deletes all templates and signatures for a user.
	DeleteAllForUser(ctx context.Context, userID entities.UserID) error
}
