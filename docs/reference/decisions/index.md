# Decision records

A decision record says why a part of the homelab is the way it is today: the context, the decision, the alternatives
weighed, the consequences, and what would change it. There is one record per decision that holds now. When a later step
replaced a decision, its record describes the one in force and names what it replaced.

The records are consolidated from the design specs, which stay in the repository as history under
[`docs/superpowers/specs/`](https://github.com/duongle-steven/homelab/tree/master/docs/superpowers/specs). A spec records
one step, and a later step may have changed it, so the record, not the spec, is the current answer. Where this homelab
holds the same decision as upstream ([khuedoan/homelab](https://github.com/khuedoan/homelab)), the record carries
upstream's reasoning and says so.

The [Explanation](../../explanation/index.md) pages say how each area works and link here for the why.

## GitOps

- [Wrapper charts synced by ApplicationSets](wrapper-charts-and-applicationsets.md): each component is a small Helm
  chart in git, rendered and checked offline, that Argo CD syncs through two ApplicationSets.
