# ITOM

ITOM carries Android VPN traffic over authenticated IMAP sessions. The Android app owns routing and split tunnelling. The Linux ingress owns account admission and can forward new streams through a separately installed exit.

## Development status

The 1.7 transport on `main` is a development build. The Android client and ingress must use the same 1.7 wire revision. The Android shell and manager come from the 1.6.0 RC11 field branch. A session owns logical TCP streams, stream credit, replay state and mailbox leases. Its upload and download schedulers run independently. Each endpoint can add an account to the authenticated grant while streams are open. During an Android bearer change, the client can replace provider sockets in the same session if the two paths overlap. A failed migration can require a new session.

The RC1 home gate requires at most 200 ms per application and per-account echo and at least 150 Mbps each way with eight accounts active, with 200 Mbps as the throughput target. The current 60-second duplex screens miss the gate. The revised plan compares six Android field builds with the public transport and the bounded pacing experiment, then specifies the next writer-admission trials. [Field comparison and RC1 plan](docs/research-1.7.0/transport-outlook/architecture.md)

The [implementation review](docs/research-1.7.0/transport-outlook/implementation-review.md) maps current code and local evidence to the design contracts.

## Repository layout

| Directory | Contents |
|---|---|
| `src/android` | Android app, global routing rules and UI |
| `src/native` | Native client, Android socket binding and packet frontend |
| `src/mailstream` | Transport scheduler, authenticated records, IMAP role ownership and tests |
| `src/core` | Server manager, user admission, encrypted exit and native-facing API |
| `src/qualification` | Local provider, native TCP workload, field gates and fault fixtures |

The matched field packages and setup steps are described in the [RC1 field guide](docs/field-1.7.0-rc1.md).

## Configure an exit

On the Linux exit host, run the ITOM server binary with `sudo ./itom install-exit`, then open `sudo itom-exit`. Set the listen and advertised addresses, start the exit, and export its pairing JSON. In the ingress server manager, open **Exit routing**, paste the pairing JSON, and review the reported verification status. A verified pairing applies to new streams.

## Run the home screen

Use the Go version specified in the modules and Python 3. From the repository root, choose a new output directory and run

```sh
python3 src/qualification/run_home.py /tmp/itom-home-screen --screen --encrypted-exit
```

The screen provisions fifteen local mailboxes, caps the production grant at eight, sends checked HTTPS traffic through the native frontend and measures light bursts, download, upload and recovery. The output directory contains receiver rates, raw probe samples, transport traces and gate failures. The full qualification matrix and the history of earlier source snapshots are documented separately. [Qualification guide](src/qualification/README.md) · [Source history](HISTORY.md)
