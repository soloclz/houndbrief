# houndbrief

`houndbrief` reads a BloodHound collection and prints a short report: who can
DCSync, who can reach a privileged object, and which accounts are easy to
attack. It needs no database and no server.

```
$ houndbrief lab.zip
5 users, 2 groups, 1 computer (RustHound-CE v2.5.20)

DCSync (2)
  alice@TEST.LOCAL on TEST.LOCAL: GetChanges, GetChangesAll
  SRVADMINS@TEST.LOCAL on TEST.LOCAL: GetChanges, GetChangesAll

Paths to privileged objects (2)
  carol@TEST.LOCAL -[GenericAll]-> SRVADMINS@TEST.LOCAL
  dave@TEST.LOCAL -[GenericWrite]-> carol@TEST.LOCAL -[GenericAll]-> SRVADMINS@TEST.LOCAL

Members of privileged objects (1)
  bob@TEST.LOCAL -[MemberOf]-> DOMAIN ADMINS@TEST.LOCAL

Kerberoastable (1)
  alice@TEST.LOCAL: MSSQLSvc/db01.test.local:1433 (password set 2019-03-14)

AS-REP roastable (1)
  bob@TEST.LOCAL
```

The report also lists delegation, properties that can hold a password, and
trusts. A section without rows is not printed.

## Install

```sh
go install github.com/soloclz/houndbrief/cmd/houndbrief@latest
```

This needs Go 1.27.4 or later. Binaries are on the
[releases page](https://github.com/soloclz/houndbrief/releases).

## Usage

```
houndbrief [--format text|json] [-o FILE] <collection>
```

`<collection>` is the directory or the ZIP file that the collector wrote.
`houndbrief` is tested with
[RustHound-CE](https://github.com/g0h4n/RustHound-CE) v2.5.20 and later.

## How to read the report

- A path ends at a privileged object: a well-known administrative user or
  group (such as Domain Admins or Backup Operators), `DNSAdmins`, a principal
  of the DCSync section, or a domain controller.
- Each step of a path shows all the rights between the two objects. One of
  them is sufficient.
- `Members of privileged objects` are paths of group membership only. The
  principal has the privileges already.
- `(deleted)` marks an object that AD has deleted. Its rights apply again if
  someone restores it.

## Limits

- The paths use ACL control rights and group membership only. They do not use
  local administrator rights, RDP, sessions or delegation.
- AD CS is not examined. For certificate services, use
  [Certipy](https://github.com/ly4k/Certipy).
- A right in the collection is not a proof of access. Deny ACEs are not
  examined.

## License

MIT. See [LICENSE](LICENSE).
