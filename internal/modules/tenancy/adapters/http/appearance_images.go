package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// The address carries the images' version, so a cached image is never stale (spec 0057).
const imageCache = "private, max-age=31536000, immutable"

// GetTenantAppearanceImage implements GET /api/v1/tenant/appearance/images/{kind}.
func (s *Server) GetTenantAppearanceImage(ctx context.Context, req GetTenantAppearanceImageRequestObject) (GetTenantAppearanceImageResponseObject, error) {
	data, typ, err := s.uc.Image(ctx, string(req.Kind))
	if err != nil {
		return nil, ToHTTP(err)
	}
	cache := imageCache
	return GetTenantAppearanceImage200ImageResponse{Body: bytes.NewReader(data), ContentType: typ,
		ContentLength: int64(len(data)), Headers: GetTenantAppearanceImage200ResponseHeaders{CacheControl: &cache}}, nil
}

// UploadTenantAppearanceImage implements PUT /api/v1/tenant/appearance/images/{kind}.
func (s *Server) UploadTenantAppearanceImage(ctx context.Context, req UploadTenantAppearanceImageRequestObject) (UploadTenantAppearanceImageResponseObject, error) {
	data, err := readImage(req.Body)
	if err != nil {
		return nil, err
	}
	a, err := s.uc.SetImage(ctx, string(req.Kind), data)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UploadTenantAppearanceImage200JSONResponse(toAppearance(a)), nil
}

// DeleteTenantAppearanceImage implements DELETE /api/v1/tenant/appearance/images/{kind}.
func (s *Server) DeleteTenantAppearanceImage(ctx context.Context, req DeleteTenantAppearanceImageRequestObject) (DeleteTenantAppearanceImageResponseObject, error) {
	a, err := s.uc.SetImage(ctx, string(req.Kind), nil)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteTenantAppearanceImage200JSONResponse(toAppearance(a)), nil
}

var errNoImage = httpx.BadRequest("Send the image as multipart/form-data in a part named file.")

func imageTooLarge() error {
	return httpx.NewError(http.StatusRequestEntityTooLarge, "payload_too_large", "An image may have up to 512 KB.")
}

// readImage reads the part named file, up to the limit of an image.
func readImage(mr *multipart.Reader) ([]byte, error) {
	if mr == nil {
		return nil, errNoImage
	}
	for {
		p, err := mr.NextPart()
		var mbe *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return nil, errNoImage
		case errors.As(err, &mbe):
			return nil, imageTooLarge()
		case err != nil:
			return nil, errNoImage
		}
		if p.FormName() != "file" {
			_ = p.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(p, domain.MaxImageBytes+1))
		_ = p.Close()
		if errors.As(err, &mbe) || len(data) > domain.MaxImageBytes {
			return nil, imageTooLarge()
		}
		if err != nil {
			return nil, errNoImage
		}
		return data, nil
	}
}
