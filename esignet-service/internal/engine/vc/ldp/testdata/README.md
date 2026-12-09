# ldp test data

- `ldp_vc/` and `vp/` hold sample MOSIP, Inji and Sunbird credentials and
  presentations. `did/` holds the DID documents their proofs reference. The
  tests serve the `did:web` documents through an in-memory did-go method;
  did-go rejects several of them (`TestGapDIDDocumentsRejected`). The
  verifier rejects did:web, so these samples only get as far as that check
  through `VerifyPresentation`; `TestSampleCredentialProofs` runs their
  proofs through vc-go directly.
- `w3c/` holds W3C Data Integrity test vectors; `w3c/README.md` gives their
  origin.
- `contexts/` is the `Config.ContextsDir` the tests use: `index.json` maps
  the context URLs the samples use, beyond the pinned set, to files.
