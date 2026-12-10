# After-ship verify watch

1. From the gx repo root, find the squash commit for
   `usage-cost-watch-verify-cost-impl` on `main`. Search the first-parent
   history for a subject that starts with the epic name followed by `: `,
   allowing the bare name and the `-impl` or `-impl-N` suffix:

   ```sh
   git log main --first-parent --extended-regexp --grep '^usage-cost-watch-verify-cost(-impl(-[0-9]+)?)?: ' --format='%H %cI %s'
   ```

   Use the squash commit's committer date as the merge date M. If multiple
   names match, verify which commit shipped this epic. Use calendar dates
   in the count script's reporting time zone, UTC+02:00, for both M and today.
   If there is no matching squash or fewer than 14 days have passed since M,
   say so in one line and stop without changing anything.

2. Count both windows from the current ticket store. The before window is
   M minus 14 days through M minus 1 day. The after window is M through M
   plus 13 days. Both `--to` dates are inclusive. Use temporary files for
   the reports. Use this host's Homebrew Python, which can parse the
   fractional timestamps in the ticket store. Run from the repo root:

   ```sh
   /opt/homebrew/bin/python3 -I scripts/count-verify-catches.py --from "$before_start" --to "$before_end" --md --json "$before_json" --classes /dev/null
   /opt/homebrew/bin/python3 -I scripts/count-verify-catches.py --from "$after_start" --to "$after_end" --md --json "$after_json" --classes /dev/null
   ```

3. Prepare one message for `gx notify`. For each window, sum the
   `fix tickets` column of the Markdown table and divide by the number
   of epic rows. Include those rates and their underlying counts, the
   average cost per verify ticket, and the bug list from step 6. Label any
   rate with no denominator as unavailable.

4. If the before rate is positive and the after rate is at least 25% lower,
   start the message with `WARNING`. Use the `gx-follow-up` skill to file a
   gx follow-up in category `bug` with both rates. If this run is a retry,
   reuse the same follow-up if it already exists. Revert nothing. In the
   message, explain that a drop under about 25% is noise because two weeks
   can only show a real change of about 50%.

5. For each window, sum `verify_cost` across the epics in the JSON report
   and divide by the sum of `verify_tickets`. The script gets
   `verify_cost` from the tickets' `actual_cost`. Compare the two averages
   with the target of a cost cut of at least 20% and say whether it was met.
   If either average is unavailable or the before average is zero, say the
   percentage cut cannot be calculated. A missed cost target fails nothing
   and does not warrant a follow-up.

6. Run the script again for the after window with the same inputs and
   `--escapes`:

   ```sh
   /opt/homebrew/bin/python3 -I scripts/count-verify-catches.py --from "$after_start" --to "$after_end" --md --json "$after_json" --classes /dev/null --escapes
   ```

   Keep only `ESC` lines whose bracketed category is `bug`. Read each
   candidate and check its ticket if needed. Include its address and title
   only if it concerns the named epic's own change and was filed after
   that epic's verify finished. Say if there are no matching bugs.

7. Send the completed message with `gx notify "$message"`. Once that
   command succeeds, delete this Schedule:

   ```sh
   gx schedules delete gx:after-ship-verify-watch
   ```

   If the run fails before a successful notification, leave the Schedule
   in place so it can try again next Monday.
