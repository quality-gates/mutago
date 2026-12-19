# Final verification of experiment 7

The initial decision at 18:14:00 UTC recorded the rebuild, gate and first offline comparison. The cold build, full test suite and isolated comparison finished later. This follow-up confirms them on tree 60da2634357838ae890dda579d5fb8482fc9bfd9.

- [Rebuild samples](rebuild.log) cover 15 source edits. The 32,811-byte increase compares the first lean image called final to the candidate called deps. The earlier combined experiment lacked the 168 bytes of documentation changes.
- [Gate results](gate-deps.log) cover the Go build, lint, targeted race tests, Python, the source restoration probes and mutation smoke test.
- [Cold build](build-cold-deps.log) completed at 18:14:17 UTC. [Image sizes](sizes.txt) agree across cold and cached builds.
- [Full Go suite](full-deps.log) passed for all 32 packages with tests. The [mounted clone checks](mounted-and-offline.log) also passed.
- [Isolated offline comparison](pair-clean.log) ran after the other local checks stopped. Each run starts a new container, invokes the CLI version command and tests the parser and importing packages. All ten runs passed. Median elapsed time was 11.196 s on the baseline and 11.258 s on the candidate. Their ranges overlap. These measurements do not cover end-to-end mutation time.

The Go base tag and Alpine packages can move. The cold logs record the base digest and installed package versions for this run.
