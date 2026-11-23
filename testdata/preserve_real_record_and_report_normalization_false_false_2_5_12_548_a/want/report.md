# BloodHound offline analysis

## Input notes

- RustHound-CE v2.5.12 writes meta.methods=0 for every mode and omits empty collections; retain the collection command and logs to distinguish mode, omissions, and failures
- users collection is missing or empty; roast and user-path results are incomplete
- domains collection is missing or empty; DCSync detection is unavailable
- computers collection is missing or empty; local/remote access cannot be assessed

## Kerberoastable candidates

- No candidates identified in the saved collection.

## AS-REP roastable candidates

- No candidates identified in the saved collection.

## Historical or unresolved ACL principals

- These ACEs do not establish an active principal; check the SID and collection scope.
- S-1-5-21-10-20-30-1101 [S-1-5-21-10-20-30-1101] (unresolved principal) --WriteDacl--&gt; Account Operators [EXAMPLE.TEST-S-1-5-32-548] [source: [sample\_groups.json](../input/sample_groups.json):EXAMPLE.TEST-S-1-5-32-548:Aces[0]]
