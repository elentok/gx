# Mock review: check the epic's branch and keep answers

- [x] The mock review check and its review Agent use the tip of the epic's branch. With no branch, they use the base, as today. Add a test where the branch is ahead of trunk. (`server/mockreview/mockreviewrun/run.go`, `server/sched/baseref.go`, `server/sched/run.go`)
- [x] When a screen does not open, the current round keeps that screen's earlier items and their answers, and adds no "did not open" item for it. A screen with no earlier item still gets one. Add tests. (`server/mockreview/groups.go`)
