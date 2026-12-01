# Maintaining product context
Administrators can add Markdown files in this directory. Files are bundled into the backend at build time, so rebuild the backend after editing. Keep content factual, short and free of secrets. Do not put provider keys, server passwords, personal data or transient logs here.

An operator may set NOCODE_AI_CONTEXT_DIR to an existing read-only mounted directory to load Markdown at request time instead. Only top-level .md files are read; symbolic links and non-regular files are rejected. Total context is limited to 32 KiB and 20 files. Invalid configured context prevents a provider request rather than silently omitting instructions.
