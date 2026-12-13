package commands

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/catancs/canvacli/internal/api"
	"github.com/catancs/canvacli/internal/auth"
	"github.com/catancs/canvacli/internal/cache"
	"github.com/catancs/canvacli/internal/config"
	"github.com/catancs/canvacli/internal/resolver"
	"github.com/spf13/cobra"
	"golang.org/x/oauth2"
)

// canvaTokenURL and apiBaseURL are variables only so tests can point the
// CLI at an httptest server.
var (
	canvaTokenURL = "https://api.canva.com/rest/v1/oauth/token"
	apiBaseURL    = api.DefaultBaseURL
	// autoWaitSleep overrides the --auto-wait sleep in tests; nil = real timer.
	autoWaitSleep func(context.Context, time.Duration) error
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
	if flagAutoWait {
		base = &api.AutoWaitTransport{Base: base, Sleep: autoWaitSleep}
	}
	httpClient := &http.Client{
		Transport: &auth.RefreshOn401Transport{
			Base:   &oauth2.Transport{Source: persisting, Base: base},
			Source: persisting,
		},
	}

	return api.NewClient(tok.AccessToken, api.WithHTTPClient(httpClient), api.WithBaseURL(apiBaseURL)), nil
}

// newResolver builds a name resolver that honours --no-cache.
func newResolver(ch *cache.Cache, cl *api.Client) *resolver.Resolver {
	return resolver.New(ch, cl).SkipCache(flagNoCache)
}

// progress is where non-essential status lines go: stderr, or nowhere
// under --quiet. Warnings and the error envelope never go through it.
func progress(cmd *cobra.Command) io.Writer {
	if flagQuiet {
		return io.Discard
	}
	return cmd.ErrOrStderr()
}

func loadCache() (*cache.Cache, error) {
	p, err := config.CacheDBPath()
	if err != nil {
		return nil, err
	}
	return cache.Open(p)
}
