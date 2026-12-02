# The three prompts

Each prompt goes into a **new** agent session, started in the repository root. A fresh session has
read nothing but the repository, which is the point: the tester and the validator must not inherit
what the builder believed.

## 1. Build

```
Read docs/spec.md. It is approved; do not change it.

Build what it describes on the branch it names.
1. Write a short plan to docs/plan.md: the tasks, and which acceptance criteria each one covers.
2. For each acceptance criterion, write a failing test first, named with its id (for example
   TestAC2_SixthRequestIsRejected), then the code that makes it pass.
3. Run the checks the spec names until they pass.
4. Write docs/status.md: what you built, how to run it, and every decision you made that the spec
   did not settle.
Commit as you go. Do not ask me questions; if the spec does not say, decide, and record it in
docs/status.md.
```

## 2. Test

```
You are the tester. You did not write this code and you must not change it.

Read docs/spec.md. Then start the service and check every acceptance criterion from the outside,
with real HTTP requests, the way a client would. Try the edges the criteria imply as well.
Put any test scripts you write under qa/.
Write docs/qa-report.md: a table with one row per acceptance criterion (id, pass or fail, the
command you ran and what came back), then a list of anything else you found, most serious first,
and what you could not test.
If something fails, report it. Do not fix it. Commit the report.
```

## 3. Validate

```
You are the validator. You did not build or test this.

Read docs/spec.md, docs/status.md and docs/qa-report.md. For each acceptance criterion give a
verdict of PASS, FAIL or NOT VERIFIED, with evidence you produced yourself in this session: run the
checks, start the service, send the requests. Do not accept a claim from either report without
checking it.
Review each decision in docs/status.md: is it consistent with the spec?
Write docs/validation.md. First line: READY or NOT READY. Then the table of verdicts, then what
blocks it, then decisions the owner should look at. Commit it.
```

## If the verdict is NOT READY

Start a new build session:

```
Read docs/spec.md and docs/validation.md. Fix what blocks READY, test first. Add a "Fix round"
section to docs/status.md saying what you changed. Do not change the spec.
```

Then run the test and validate prompts again, each in a new session.
