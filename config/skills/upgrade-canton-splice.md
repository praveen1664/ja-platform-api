---
name: upgrade-canton-splice
description: Upgrade Canton Splice to a target version on mainnet and testnet for the ja-canton project.
triggers:
  - "upgrade splice"
  - "update splice"
  - "ensure splice version"
  - "bump splice"
  - "upgrade canton splice"
  - "update canton splice"
  - "update canton"
  - "upgrade canton"
---

## When to use this skill

When asked to ensure or upgrade Splice to a specific version on ja-canton mainnet/testnet.

## Procedure

1. Check the current Splice version in both Helm chart paths, deployed using Kustomize:
   - mainnet: `ovh/clusters/apps-prod-1/ja-canton/validator-mainnet`
   - testnet: `ovh/clusters/apps-prod-1/ja-canton/validator-testnet`

2. If the release notes are not linked in the message, you can find them here:
   `https://docs.canton.network/global-synchronizer/release-notes/splice`.
   Critical attention: the full page contains the release notes for ALL versions, do not read the entire page. Instead,
   fetch it and try to extract only the release notes for the intended target version.

3. If the `splice-participant` or `splice-validator` are outdated, change their version tags in the Kustomize/Helm chart config for that path.
   Make any changes to values as requested in the release notes.

4. Open a PR with the changes.
   Explicitly note any changes aside from the version bump in the pull request.

## Other notes

- We run both a validator (not super validator) and participant, both must be updated
- Testnet is updated before mainnet always, and generally is 1 version ahead. You can check git history for previous updates to
  testnet when updating mainnet to verify if any changes were made.
- The release notes will contain information for the validators and participants, but also for super validators (SVs), apps and
  other components. Filter for the information relevant for our deployments.
