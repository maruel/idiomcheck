# Pending idiomcheck release notes
- The README now says to pass `context.WithoutCancel(t.Context())` to a cleanup whose work must not be canceled; `t.Context()` is canceled before cleanups run however early it is read.
