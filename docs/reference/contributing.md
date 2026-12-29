# Contributing

## Bug reports and ideas

Open [an issue](https://github.com/duongle-steven/homelab/issues) on this repository. Say which environment it is
(sandbox, testbed or your own hardware), what you ran and what it printed. Leave out domains, addresses and secrets of a
real home.

A security problem goes in no public issue: describe only that you found one, and wait to be contacted.

## Changes

1. Fork the repository and branch from `master`.
2. Make the change, with the docs it touches in the same pull request ([Write the docs](../how-to/extend/write-the-docs.md)).
3. Run the basic checks in the development shell: `scripts/ci-check all` ([CI](../how-to/operate/ci.md)).
4. Run what the change can affect in [your own sandbox](../how-to/install/sandbox.md): commit, then `just dev`.
5. Open the pull request into `master`. It merges once `checks` passed.

Commits follow [Conventional Commits](https://www.conventionalcommits.org): the next release's number and its upgrade
notes come from them ([Releases](../how-to/operate/releases.md)).

## A fix for upstream too

This is a fork of [Khue Doan's homelab](https://github.com/khuedoan/homelab), and the two have diverged. A change that
also applies there goes to that repository as its own pull request, from a branch of its `master`.
