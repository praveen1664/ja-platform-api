package service

// PullRequestRef represents a simplified pull request reference used across
// project and K8s app pull request listings.
type PullRequestRef struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}
