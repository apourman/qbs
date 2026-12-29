package usecases

import (
	"io/fs"

	backlog "github.com/apourman/qbs/core/backlog/domain"
)

// GetAssetUseCase opens an image an item embeds.
type GetAssetUseCase struct{ images backlog.Images }

// NewGetAssetUseCase returns the use case over images.
func NewGetAssetUseCase(images backlog.Images) GetAssetUseCase {
	return GetAssetUseCase{images}
}

// Execute returns the image called name, or an error matching fs.ErrNotExist.
func (u GetAssetUseCase) Execute(name string) (fs.File, error) { return u.images.Open(name) }
