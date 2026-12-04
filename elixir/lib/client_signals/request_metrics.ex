if Code.ensure_loaded?(:telemetry) do
  defmodule ClientSignals.RequestMetrics do
    @moduledoc """
    Emits the canonical telemetry event for requests classified using client signals.
    """

    @event [:client_signals, :request]

    @doc """
    Emits one request observation with the bounded metric labels.

    `:integration` defaults to `"none"` for callers that classify requests
    themselves and do not set it.
    """
    def observe(labels) when is_map(labels) do
      :telemetry.execute(@event, %{count: 1}, Map.put_new(labels, :integration, "none"))
    end
  end
end
