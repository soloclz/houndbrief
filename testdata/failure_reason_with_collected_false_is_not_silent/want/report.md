# BloodHound offline analysis

## Input notes

- RustHound-CE v2.5.12 writes meta.methods=0 for every mode and omits empty collections; retain the collection command and logs to distinguish mode, omissions, and failures
- local-group collection was attempted on 0/2 computers; the missing AdminTo/CanRDP/CanPSRemote/ExecuteDCOM edges are unknown, not absent
- AdminTo on FRONTEND.EXAMPLE.TEST reported FailureReason with Collected=false: ACCESS_DENIED

## Kerberoastable candidates

- ALICE@EXAMPLE.TEST [S-1-5-21-10-20-30-1001] (enabled=True, admincount=False): SPN account: review the long-term key and service use (serviceprincipalnames=["HTTP/frontend.example.test"]) [source: [20260911000000\_EXAMPLE.TEST\_users.json](../input/20260911000000_EXAMPLE.TEST_users.json):S-1-5-21-10-20-30-1001:Properties.serviceprincipalnames]

## AS-REP roastable candidates

- BOB@EXAMPLE.TEST [S-1-5-21-10-20-30-1002] (enabled=True, admincount=None): pre-authentication disabled: review the account password (dontreqpreauth=true) [source: [20260911000000\_EXAMPLE.TEST\_users.json](../input/20260911000000_EXAMPLE.TEST_users.json):S-1-5-21-10-20-30-1002:Properties.dontreqpreauth]

## Delegation settings

- A recorded delegation setting identifies a boundary to verify; it does not establish a usable route.
- Unconstrained delegation: BACKEND$
- Constrained delegation: FRONTEND$ -&gt; target objects: BACKEND.EXAMPLE.TEST [S-1-5-21-10-20-30-2002]
- Constrained delegation: alice -&gt; target objects: BACKEND.EXAMPLE.TEST [S-1-5-21-10-20-30-2002], UNRESOLVED.EXAMPLE.TEST [not in collection]

## DCSync grant combinations

- Grants are combined within each domain through recorded membership; verify effective access and deny ACEs.
- ALICE@EXAMPLE.TEST -&gt; EXAMPLE.TEST; grants: ALICE@EXAMPLE.TEST:GetChanges [source: [20260911000000\_EXAMPLE.TEST\_domains.json](../input/20260911000000_EXAMPLE.TEST_domains.json):S-1-5-21-10-20-30:Aces[0]]; ALICE@EXAMPLE.TEST:GetChangesAll [source: [20260911000000\_EXAMPLE.TEST\_domains.json](../input/20260911000000_EXAMPLE.TEST_domains.json):S-1-5-21-10-20-30:Aces[1]]

## Object control

```text
alice
└── ForceChangePassword → bob [1]
```

- [1] bob [user]: Source: [20260911000000\_EXAMPLE.TEST\_users.json](../input/20260911000000_EXAMPLE.TEST_users.json):S-1-5-21-10-20-30-1002:Aces[0]

## Recorded local access

- FRONTEND.EXAMPLE.TEST AdminTo: failed  [[20260911000000\_EXAMPLE.TEST\_computers.json](../input/20260911000000_EXAMPLE.TEST_computers.json):S-1-5-21-10-20-30-2001:LocalGroups[0]]
