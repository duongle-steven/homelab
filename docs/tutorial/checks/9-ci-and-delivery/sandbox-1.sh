# Argo Events: Forgejo's webhook into the EventSource, through the EventBus, to the Sensor that starts a run
kubectl -n ci get eventsources,sensors,eventbus
# expect: forgejo
# expect: default
