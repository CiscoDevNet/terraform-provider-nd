---
page_title: "Vrf/Network Attachment Deployment - terraform-provider-nd"
subcategory: ""
description: |-
  Explains how the provider deploys VRF and Network attachments and how to troubleshoot deployment.
---

# Vrf/Network Attachment Deployment

`nd_vrfs` and `nd_networks` use the same deployment runner. It controls when
groups start, how attachment status is checked, and when to retry. Each resource
supplies its own Nexus Dashboard requests and completion checks.

## How deployment runs

1. **Build the groups.** Each group contains one VRF or Network and the exact
   switches selected for deployment or detach cleanup.
2. **Reserve the fabric.** The provider takes a fabric reservation and then a
   deploy lock. Other operations using that fabric lock wait within the same
   provider process. Other fabrics can proceed independently.
3. **Start each group.** A group can start after its predecessor submits or
   finishes. If it shares a switch with an earlier group, it waits for that
   group to finish.
4. **Submit and check the result.** The provider submits the deploy request and
   polls the selected attachments. A successful response confirms that Nexus
   Dashboard accepted the request. Attachment readback confirms completion.

## Completion and retries

An ordinary deployment completes when the selected attachments report
`deployed` and the readback confirms the current submission. Detach cleanup
completes when each attachment is absent or reports `notApplicable` and is
detached. Cleanup can finish on the first read if Nexus Dashboard already
reports that result.

If a deployment response is lost or ambiguous, the provider reads the
attachment status before deciding whether to retry. If observations stop
changing, the runner can resubmit the same group. A definitive rejection or a
timeout returns an error for the affected group.

## What each resource checks

| Resource | Submission | Completion |
| --- | --- | --- |
| `nd_vrfs` | Previews the selected attachments, then submits deploy. | After attachment convergence, ordinary deployment waits for the affected switches to report `inSync`. Detach cleanup ends at attachment convergence. |
| `nd_networks` | Submits Network deploy directly. | Ordinary deployment and detach cleanup both use attachment readback to confirm completion. |

For VRFs, the final switch check reads pending configuration before refreshing
switch inventory. The inventory status determines whether the switch is
`inSync`. Pending configuration helps diagnose a timeout.

## Troubleshooting

| What you see | What to check |
| --- | --- |
| A group is waiting to start | Look for another deployment on the same fabric or unfinished work on a shared switch. |
| A submitted group is still polling | Check the attachment status for the exact resource and switch in the provider logs. |
| A group is being retried | Check that group's deployment history in Nexus Dashboard. |
| VRF attachments are deployed and the apply is still waiting | Check pending configuration and inventory sync status on the affected switches. |
| Terraform reports a rejection or timeout | Check the resource and switch named in the diagnostic. Review the next plan before applying again. |
