package datasources

import "github.com/google/go-github/v94/github"

func getGitHubClient(ds *datasourceBase) (*github.Client, error) {
	options := []github.ClientOptionsFunc{}
	// Get a host rule if any was defined
	relevantHostRule := ds.getHostRuleForHost("api.github.com")
	// Add the token to the client
	if relevantHostRule != nil {
		token := relevantHostRule.TokenExpanded()
		// But only if the token is set
		if len(token) > 0 {
			options = append(options, github.WithAuthToken(token))
		}
	}
	// Create the client
	return github.NewClient(options...)
}
