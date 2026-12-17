# The night's quiet hours: alerts below critical wait until morning
grep -E 'start_time|end_time' system/monitoring-system/values.yaml
# expect: "23:45"
# expect: "08:45"
