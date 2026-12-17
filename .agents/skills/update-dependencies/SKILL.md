---
name: update-dependencies
description: Handle user-requested updates in general, including dependencies and versions. Use whenever the user asks to update, upgrade, bump, or refresh anything, even if it is not covered by this skill.
---

# Update Dependencies

This skill is not limited to the sections below. If the user asks for an
update-related request not covered here, inspect the project and do it. Explicit
user instructions override the defaults in this skill.

For every update:

- Inspect the project first. Discover targets yourself, for example with `grep`.
  Never rely on a hardcoded inventory of tools or files, it may be outdated.
- Never guess a version. Always check the latest stable version in the source
  registry or official release page first.
- Keep the same tag style: keep `v` prefix if present, drop if absent.
- Keep the same variant suffix, if present.
- Skip prerelease tags (`-alpha`, `-beta`, `-rc`, `nightly`) and floating tags
  such as `latest`.
- If no stable tag matches the current variant, stop and report it. Never invent
  a tag.
- Finish with a table of old version to new version, per file.

## 1. Dockerfile `COPY --from` dependencies

1. Inspect `Dockerfile` and find every `COPY --from=<image>:<version>` line.
   That list is the target.
2. For each image, work out its registry from the image name:
   - No registry host, for example `<name>` or `<namespace>/<name>`: Docker Hub.
     List tags at
     `https://hub.docker.com/v2/repositories/<repository>/tags?page_size=100`
     with `curl`, or open the repository page in Docker Hub.
   - Registry host present, for example `<host>/<repository>`: use that
     registry. List tags with its tags API, or open its package page.
3. Pick the latest stable tag matching the current variant, then edit only the
   version tag on that line:

```text
<image>:<old variant> -> <image>:<latest same variant>
```

Never change, unless the user explicitly asks:

- apt packages or other vital pinned versions in the `Dockerfile`
- base images (`FROM ...`)
- source or destination paths on the `COPY` line
- any other version that is not a `COPY --from` tag

## 2. Go version

1. Find the latest stable Go version at `https://go.dev/dl/`.
2. Confirm the matching Docker tag exists on Docker Hub (`library/golang`), with
   the same variant suffix used in `Dockerfile`.
3. Find the current version yourself (grep it), then search the project for
   every pin of it, for example searching for the old version string and for
   `golang:` image tags. At minimum cover occurrences in:
   - the `golang` base image in `Dockerfile`
   - the `go <version>` line in every `go.mod`
   - any formatter or tool config pinning a Go version, such as a `langVersion`
     entry
4. Update every pin found to the same new version. Preserve each file format:
   bare version, `go`-prefixed version, image suffix, and so on. The numbers
   must be identical everywhere.

Do not update Go dependencies, unless the user explicitly asks:

- Never run `go get -u` or similar upgrade commands.
- Never edit `require` blocks or `go.sum`.
- Change only version pins of Go itself.

## Finish

1. Run `git diff` and confirm only the intended lines changed.
2. Report old to new version for each file changed.
3. State clearly what you did not touch.
