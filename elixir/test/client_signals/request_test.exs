defmodule ClientSignals.RequestTest do
  use ExUnit.Case, async: true

  alias ClientSignals.Request

  @root Path.expand("../../..", __DIR__)

  test "classify/3 follows shared request fixtures" do
    for case <- fixture("request-classification-fixtures.json") do
      headers = case["headers"]

      assert Request.classify(
               headers["Fly-Client-Interactive"],
               headers["Fly-Client-Agent"],
               headers["Fly-Client-CI"]
             ) == %{
               operator: case["want"]["operator"],
               agent: case["want"]["agent"]
             },
             case["name"]
    end
  end

  test "integration/2 follows shared integration fixtures" do
    for case <- fixture("integration-fixtures.json") do
      headers = case["headers"]

      assert Request.integration(
               headers["Fly-Client-Interactive"],
               headers["Fly-Client-Integration"]
             ) == case["want"],
             case["name"]
    end
  end

  test "known integrations match the shared spec" do
    assert Request.known_integrations() == fixture("integrations.json")["integrations"]
  end

  test "tracked_route/4 follows shared route fixtures" do
    for case <- fixture("route-fixtures.json") do
      assert Request.tracked_route(
               case["method"],
               case["routeTemplate"],
               case["requestPath"],
               case["prefixes"]
             ) == {case["wantRoute"], case["tracked"]},
             case["name"]
    end
  end

  defp fixture(name) do
    @root
    |> Path.join("spec/#{name}")
    |> File.read!()
    |> SimpleJSON.decode!()
  end
end
