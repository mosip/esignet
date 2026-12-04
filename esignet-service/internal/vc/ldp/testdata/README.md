# ldp test data

- `ldp_vc/` and `vp/` hold sample MOSIP, Inji and Sunbird credentials and
  presentations. `did/` holds the DID and HTTPS key documents their proofs
  reference. The tests serve the `did:web` documents through an in-memory
  did-go method; did-go rejects several of them (`TestGapDIDDocumentsRejected`).
  vc-go does not resolve HTTPS key documents, so those are unused.
- The unsigned presentations in `vp/` (`P256HolderBindingVP.json`,
  `VPWithMissingHolder.json` and others without a `proofValue`/`jws`) are kept
  as samples but not run: vc-go rejects them before any check they target.
- `w3c/` holds W3C Data Integrity test vectors; `w3c/README.md` gives their
  origin.
- `contexts/` is the `Config.ContextsDir` the tests use: `index.json` maps
  the context URLs the samples use, beyond the pinned set, to files.
