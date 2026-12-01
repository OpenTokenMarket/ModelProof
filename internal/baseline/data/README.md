Official baselines, one JSON file per model, built with

    modelproof baseline -model <id> -source "<where measured>" -o internal/baseline/data/<id>.json run1.json run2.json ...

from runs (`modelproof run ... -json runN.json`) against the model's official
channel (OpenTokenMarket's own offers). Files here are built into the binary.
