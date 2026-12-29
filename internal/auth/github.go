package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"
)

const (
	githubTimeout     = 8 * time.Second
	githubMaxResponse = 1 << 20
)

// GitHub finds out which GitHub account a browser belongs to.
type GitHub struct {
	oauth   oauth2.Config
	userURL string
}

// NewGitHub takes the ID and the secret of an OAuth app that is registered at GitHub.
func NewGitHub(clientID, clientSecret string) *GitHub {
	endpoint := endpoints.GitHub
	endpoint.AuthStyle = oauth2.AuthStyleInParams

	// No scopes: the public profile is enough. No redirect URL: GitHub uses the one from the app.
	return &GitHub{
		oauth:   oauth2.Config{ClientID: clientID, ClientSecret: clientSecret, Endpoint: endpoint},
		userURL: "https://api.github.com/user",
	}
}

// SignInURL returns the GitHub page where the person confirms the sign-in.
func (g *GitHub) SignInURL(state, verifier string) string {
	return g.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// UserID exchanges the code from GitHub for the ID of the account. The ID never changes, unlike the name.
func (g *GitHub) UserID(ctx context.Context, code, verifier string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, githubTimeout)
	defer cancel()

	token, err := g.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return 0, fmt.Errorf("exchange the GitHub code: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.userURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")

	// The token is used once, here, and is not stored.
	resp, err := g.oauth.Client(ctx, token).Do(req)
	if err != nil {
		return 0, fmt.Errorf("get the GitHub account: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("get the GitHub account: status %d", resp.StatusCode)
	}

	var user struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, githubMaxResponse)).Decode(&user); err != nil {
		return 0, fmt.Errorf("read the GitHub account: %w", err)
	}
	if user.ID == 0 {
		return 0, errors.New("the GitHub account has no ID")
	}

	return user.ID, nil
}
