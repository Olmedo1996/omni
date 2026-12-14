// Package dns implements the sso DNS port with the standard resolver.
package dns

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/sso/app"
)

// Resolver implements app.DNS.
type Resolver struct{ r *net.Resolver }

var _ app.DNS = Resolver{}

// New returns a Resolver using the system resolver.
func New() Resolver { return Resolver{r: net.DefaultResolver} }

// LookupTXT returns the TXT records of name; none (not an error) when the name has none.
func (x Resolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	recs, err := x.r.LookupTXT(ctx, name)
	var de *net.DNSError
	if errors.As(err, &de) && de.IsNotFound {
		return nil, nil
	}
	return recs, err
}
