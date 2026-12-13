package api

import (
	"context"
	"net/http"
	"net/url"
)

type pageEnvelope[T any] struct {
	Items        []T    `json:"items"`
	Continuation string `json:"continuation"`
}

func Paginate[T any](ctx context.Context, c *Client, path string, visit func(T) error) error {
	cursor := ""
	for {
		full := path
		if cursor != "" {
			sep := "?"
			if u, _ := url.Parse(path); u != nil && u.RawQuery != "" {
				sep = "&"
			}
			full = path + sep + "continuation=" + url.QueryEscape(cursor)
		}
		// doJSON status-checks every page, so an error on page 2+ surfaces
		// as an *APIError instead of looking like an empty last page.
		var env pageEnvelope[T]
		if err := c.doJSON(ctx, http.MethodGet, full, nil, &env); err != nil {
			return err
		}
		for _, it := range env.Items {
			if err := visit(it); err != nil {
				return err
			}
		}
		if env.Continuation == "" {
			return nil
		}
		cursor = env.Continuation
	}
}
