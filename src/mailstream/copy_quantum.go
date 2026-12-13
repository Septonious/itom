package mailstream

// StreamCopySize leaves room for the largest stream ID and offset, the
// authenticated header and tag, and the bundle's per-record length. Eight
// full application reads then fit a 256 KiB DATA publication. Short reads
// remain immediately writable and never wait for the buffer to fill.
const StreamCopySize = maxMailPlain/8 - 80
