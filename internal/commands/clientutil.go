package commands

import (
	"context"
	"errors"
	"net/http"
	"os"

	"github.com/catancs/canvacli/internal/api"
	"github.com/catancs/canvacli/internal/auth"
	"github.com/catancs/canvacli/internal/cache"
	"github.com/catancs/canvacli/internal/config"
	"golang.org/x/oauth2"
)

// canvaTokenURL and apiBaseURL are variables only so tests can point the
// CLI at an httptest server.
var (
	canvaTokenURL = "https://api.canva.com/rest/v1/oauth/token"
	apiBaseURL    = api.DefaultBaseURL
)

func loadClient(ctx context.Context) (*api.Client, error) {
	tokPath, err := config.TokenPath()
	if err != nil {
		return nil, err
	}
	tok, err := auth.LoadToken(tokPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errors.New("auth_required: run `canva login` first")
		}
		return nil, err
	}
	conf := &oauth2.Config{
		ClientID:     clientID(),
		ClientSecret: clientSecret(),
		Endpoint:     oauth2.Endpoint{TokenURL: canvaTokenURL},
	}
	src := oauth2.ReuseTokenSource(tok, conf.TokenSource(ctx, tok))
	persisting := auth.NewPersistingSource(src, tokPath)

	var base http.RoundTripper = http.DefaultTransport
	if FlagDebug() {
		base = &api.DebugTransport{Base: base}
	}
	httpClient := &http.Client{
		Transport: &auth.RefreshOn401Transport{
			Base:   &oauth2.Transport{Source: persisting, Base: base},
			Source: persisting,
		},
	}

	return api.NewClient(tok.AccessToken, api.WithHTTPClient(httpClient), api.WithBaseURL(apiBaseURL)), nil
}

func loadCache() (*cache.Cache, error) {
	p, err := config.CacheDBPath()
	if err != nil {
		return nil, err
	}
	return cache.Open(p)
}
