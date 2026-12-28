# Fewer background-task pauses

- [x] Raise the background-task hold limit from 60 to 120 minutes, and update text that names the old limit
- [x] Composer state tests: already fixed on main by 6d5f1af51 (100 of 100 runs passed)
- [x] Unreadable-question tests: rerun on main, fix what fails or is flaky
- [x] File watching tests: slow fseventsd on the Mac; 40 of 40 passed after restarting it, no code change
- [x] "Dead run with work pauses" test: rerun on main, fix what fails or is flaky
