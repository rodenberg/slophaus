// Package updates will check for new releases (F-UPDATE). For now it only
// holds the version: the update feed needs the public repository, which
// does not exist yet (section 17.4 of the plan).
package updates

// Version is the version of this build, set at release time with
// -ldflags "-X slophaus/src/features/updates.Version=...".
var Version = "0.1.0-dev"
