package service

// Domain identifiers repeated across the service layer.
//
// Named not for tidiness but because a typo in any of them is silent: a mistyped label
// means the PR is no longer recognised as ours and never gets cleaned up, a mistyped
// filename means the release values are read from a file that does not exist and the app
// looks empty rather than broken.
const (
	// apiCreatedLabel marks every pull request this API opens, and is what the PR
	// endpoints match on to decide a PR is theirs to touch.
	apiCreatedLabel = "created_by:ja-platform-api"

	// valuesFileName is the default Helm release values file inside an app directory.
	valuesFileName = "values.yaml"

	// kustomizationFileName is the file that lists an app directory's resources.
	kustomizationFileName = "kustomization.yaml"

	// treeEntryBlob is the GitHub tree entry type for a file, as opposed to a directory.
	treeEntryBlob = "blob"
)
