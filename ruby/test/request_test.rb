# frozen_string_literal: true

require_relative "test_helper"

class ClientSignalsRequestTest < Minitest::Test
  include FixtureHelpers

  Request = ClientSignals::Request

  def test_classification_matches_the_shared_fixtures
    fixture("request-classification-fixtures.json").each do |f|
      got = Request.classify_headers(f["headers"])

      assert_equal f["want"]["operator"], got[:operator], f["name"]
      assert_equal f["want"]["agent"], got[:agent], f["name"]
    end
  end

  def test_classify_ssh_env_matches_the_shared_fixtures
    fixture("ssh-env-classification-fixtures.json").each do |f|
      got = Request.classify_ssh_env(f["env"])

      assert_equal f["want"]["operator"], got[:operator], f["name"]
      assert_equal f["want"]["agent"], got[:agent], f["name"]
    end
  end

  def test_mcp_client_labels_match_the_shared_spec
    want = fixture("mcp-clients.json")["rules"].map { |rule| rule["client"] }.uniq

    assert_equal want, Request::MCP_CLIENT_LABELS,
      "the mirrored MCP client labels have drifted from spec/mcp-clients.json"
  end

  def test_an_mcp_client_label_is_a_known_agent
    assert_equal "zed", Request.normalize_agent("Zed")
    assert_equal "claude-code", Request.normalize_agent("claude-code")
  end

  def test_route_selection_matches_the_shared_fixtures
    fixture("route-fixtures.json").each do |f|
      route, tracked = Request.tracked_route(
        f["method"], f["routeTemplate"], f["requestPath"], f["prefixes"]
      )

      assert_equal f["wantRoute"], route, f["name"]
      assert_equal f["tracked"], tracked, f["name"]
    end
  end

  def test_classify_takes_the_three_values_directly
    assert_equal(
      { operator: "agent", agent: "codex" },
      Request.classify("false", "codex", nil)
    )
  end

  def test_a_missing_sentinel_is_uninstrumented_whatever_else_arrived
    assert_equal(
      { operator: "uninstrumented", agent: "none" },
      Request.classify(nil, "claude-code", "true")
    )
  end

  def test_an_unknown_agent_is_bounded
    assert_equal "other", Request.normalize_agent("some-new-agent")
  end

  def test_an_agent_that_is_not_a_bare_tool_name_is_none
    assert_equal "none", Request.normalize_agent("claude code/1.0")
    assert_equal "none", Request.normalize_agent("-leading-dash")
    assert_equal "none", Request.normalize_agent("a" * 65)
    assert_equal "none", Request.normalize_agent(nil)
  end

  def test_classify_headers_reads_a_hash_with_canonical_names
    got = Request.classify_headers(
      "Fly-Client-Interactive" => "true",
      "Fly-Client-Agent" => "Claude-Code",
    )

    assert_equal({ operator: "agent", agent: "claude-code" }, got)
  end

  INVALID_UTF8 = "\xff".dup.force_encoding(Encoding::UTF_8)
  INTERACTIVE_ENV = "LC_FLY_CLIENT_INTERACTIVE"

  def test_an_invalidly_encoded_ssh_interactive_value_is_uninstrumented
    got = Request.classify_ssh_env(INTERACTIVE_ENV => INVALID_UTF8, "LC_FLY_CLIENT_AGENT" => "claude-code")

    assert_equal Request::UNINSTRUMENTED, got
  end

  def test_an_invalidly_encoded_ssh_agent_value_is_none
    got = Request.classify_ssh_env(INTERACTIVE_ENV => "1", "LC_FLY_CLIENT_AGENT" => INVALID_UTF8)

    assert_equal({ operator: "interactive", agent: "none" }, got)
  end

  def test_an_invalidly_encoded_ssh_ci_value_is_not_ci
    got = Request.classify_ssh_env(INTERACTIVE_ENV => "0", "LC_FLY_CLIENT_CI" => INVALID_UTF8)

    assert_equal({ operator: "automated_unattributed", agent: "none" }, got)
  end

  def test_prefix_matching_respects_segment_boundaries
    _, tracked = Request.tracked_route("GET", nil, "/v10/apps", ["/v1"])
    refute tracked, "/v1 must not match /v10"

    _, tracked = Request.tracked_route("GET", nil, "/v1/apps", ["/v1"])
    assert tracked
  end
end
