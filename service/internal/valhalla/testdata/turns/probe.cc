// Offline #300 fixture only. See README.md for source pins and limits.
#include <valhalla/baldr/graphreader.h>
#include <valhalla/sif/autocost.h>
#include <rapidjson/document.h>
#include <boost/property_tree/json_parser.hpp>

#include <algorithm>
#include <array>
#include <charconv>
#include <cmath>
#include <iostream>
#include <map>
#include <sstream>
#include <stdexcept>
#include <string>
#include <string_view>
#include <vector>

namespace {
using namespace valhalla;
using namespace valhalla::baldr;
using namespace valhalla::sif;

void require(bool ok, const char* message) {
  if (!ok)
    throw std::runtime_error(message);
}

uint64_t stamp_from(std::string_view text) {
  uint64_t stamp = 0;
  auto end = text.data() + text.size();
  auto result = std::from_chars(text.data(), end, stamp);
  require(result.ec == std::errc{} && result.ptr == end && stamp != 0, "invalid tile stamp");
  return stamp;
}

constexpr uint64_t via = 314759192;
struct Arm {
  uint64_t way;
  uint64_t start;
  uint64_t end;
  GraphId id{};
  graph_tile_ptr tile{};
  const DirectedEdge* edge = nullptr;
};

void require_arm(bool ok, const Arm& arm, const char* message) {
  if (!ok)
    throw std::runtime_error(std::string(message) + " way " + std::to_string(arm.way) +
                             " nodes " + std::to_string(arm.start) + " -> " +
                             std::to_string(arm.end));
}

using Arms = std::array<Arm, 11>;

constexpr uint64_t base_id = 9000000000000300000ULL;
Arm synthetic(uint64_t way, uint64_t start, uint64_t end) {
  return {base_id + way, base_id + start, base_id + end};
}

Arms find_arms(GraphReader& reader, uint64_t stamp) {
  // 1773701550 is a footway crossing on the second approach.
  Arms arms{{{1298044815, 11268027481, via}, {1157945285, 1773701550, via},
             {220168920, via, 25599379}, {28638795, via, 1759742085},
             synthetic(11, 1, 3), synthetic(12, 2, 3), synthetic(13, 3, 5),
             synthetic(14, 5, 6), synthetic(15, 5, 7), synthetic(16, 7, 6),
             synthetic(17, 6, 9)}};
  const auto tiles = reader.GetTileSet();
  require(!tiles.empty() && tiles.size() <= 64, "unexpected fixture tile count");
  size_t remaining = 500000;
  for (const auto& base : tiles) {
    auto tile = reader.GetGraphTile(base);
    require(tile && tile->id() == base && tile->header()->dataset_id() == stamp,
            "missing or mismatched fixture tile");
    const auto edges = tile->GetDirectedEdges();
    require(edges.size() <= remaining, "fixture exceeds directed edge limit");
    remaining -= edges.size();
    for (size_t i = 0; i < edges.size(); ++i) {
      const auto* edge = &edges[i];
      if (edge->is_shortcut())
        continue;
      const auto info = tile->edgeinfo(edge);
      for (auto& arm : arms) {
        if (info.wayid() != arm.way)
          continue;
        auto nodes = info.osm_node_ids();
        require_arm(nodes.size() >= 2, arm, "missing OSM endpoints for");
        if (!edge->forward())
          std::reverse(nodes.begin(), nodes.end());
        if (nodes.front() != arm.start || nodes.back() != arm.end) {
          if (arm.way >= base_id && (nodes.front() != arm.end || nodes.back() != arm.start)) {
            std::cerr << "tile endpoints " << nodes.front() << " -> " << nodes.back() << std::endl;
            require_arm(false, arm, "changed or truncated endpoints for");
          }
          continue;
        }
        if (arm.way == base_id + 13) {
          // The tile retains endpoint IDs only. Check the bend at shape precision.
          const auto& shape = info.shape();
          require(shape.size() == 3 && std::llround(shape[1].lat() * 1e6) == 57230300 &&
                      std::llround(shape[1].lng() * 1e6) == 11809000, "missing way 13 bend");
        }
        require_arm(!arm.edge, arm, "ambiguous directed arm");
        arm.id = base + i;
        arm.tile = tile;
        arm.edge = edge;
      }
    }
  }
  for (const auto& arm : arms)
    require_arm(arm.edge, arm, "missing directed arm");
  return arms;
}

cost_ptr_t default_auto() {
  rapidjson::Document request;
  request.Parse(R"({"costing_options":{"auto":{}}})");
  Costing options;
  google::protobuf::RepeatedPtrField<CodedDescription> warnings;
  ParseAutoCostOptions(request, "/costing_options/auto", &options, warnings);
  require(warnings.empty(), "unexpected auto costing warning");
  return CreateAutoCost(options);
}

void check_arm(const Arm& arm, const cost_ptr_t& car) {
  const auto* edge = arm.edge;
  require(edge->use() == Use::kRoad && car->Allowed(edge, arm.tile) && car->IsAccessible(edge) &&
              !(edge->reverseaccess() & kAutoAccess) && !car->IsClosed(edge, arm.tile) &&
              edge->surface() != Surface::kImpassable && !edge->destonly(),
          "expected open one-way auto arm");
  require(!(edge->access_restriction() & kAutoAccess) &&
              (arm.way >= base_id || (!edge->part_of_complex_restriction() &&
               !edge->start_restriction() && !edge->end_restriction())),
          "unsupported history or access restriction");
}

EdgeLabel origin(const Arm& in, const cost_ptr_t& car) {
  uint8_t flow = 0;
  const auto cost = car->PartialEdgeCost(in.edge, in.id, in.tile, TimeInfo::invalid(), flow, 0, 1);
  bool destonly = false;
  auto mask = car->GetExemptedAccessRestrictions(in.edge, in.tile, in.id, 0, 0, &destonly);
  EdgeLabel label(kInvalidLabel, in.id, in.edge, cost, cost.cost, sif::TravelMode::kDrive,
                  in.edge->length(), kInvalidRestriction, !car->IsClosed(in.edge, in.tile),
                  (flow & kDefaultFlowMask) != 0, InternalTurn::kNoTurn, 0, destonly,
                  (in.edge->forwardaccess() & kTruckAccess) != 0, mask);
  label.set_origin();
  return label;
}

// The relation is an independent expectation. Never use it to generate an answer.
constexpr bool agrees(bool prohibited, bool allowed, bool restricted, bool simple_bit) {
  return !restricted && simple_bit == prohibited && allowed != prohibited;
}
static_assert(agrees(true, false, false, true) && agrees(false, true, false, false));
static_assert(!agrees(true, true, false, true) && !agrees(true, false, false, false));
static_assert(!agrees(false, false, false, false) && !agrees(false, true, true, false));

struct Decision {
  bool allowed, restricted, simple;
  uint8_t idx, mask;
  bool destonly;
};

constexpr bool history_agrees(bool expected, const Decision& d) {
  return d.allowed && !d.simple && d.restricted == expected;
}
static_assert(history_agrees(true, {true, true, false}));
static_assert(history_agrees(false, {true, false, false}));
static_assert(!history_agrees(true, {true, false, false})); // ignored relation
static_assert(!history_agrees(true, {false, false, true})); // simple denial
static_assert(!history_agrees(false, {true, true, false})); // leaked history

Decision evaluate(const std::vector<EdgeLabel>& history, const Arm& out,
                  const NodeInfo* junction, const cost_ptr_t& car) {
  const auto& pred = history.back();
  auto local = out.edge->localedgeidx();
  require(local < kMaxTurnRestrictionEdges && local != pred.opp_local_idx(), "invalid or reversing turn");
  uint8_t idx = kInvalidRestriction;
  auto mask = pred.destonly_access_restr_mask();
  bool destonly = false;
  const bool allowed = car->Allowed(out.edge, pred, out.tile, out.id, 0, junction->timezone(),
                                    idx, mask, &destonly);
  const bool restricted = car->Restricted(out.edge, pred, history, out.tile, out.id, true,
                                          nullptr, 0, junction->timezone());
  const bool simple = (pred.restrictions() & (1u << local)) != 0;
  return {allowed, restricted, simple, idx, mask, destonly};
}

void observe(const Arm& in, const Arm& out, const NodeInfo* junction, const cost_ptr_t& car,
             std::ostream& rows) {
  const auto [allowed, restricted, simple, idx, mask, destonly] =
      evaluate({origin(in, car)}, out, junction, car);
  require(agrees(in.way == 1298044815 && out.way == 220168920, allowed, restricted, simple),
          "unexpected direct turn decision or restriction bit");
  rows << in.way << '\t' << in.id.value << '\t' << out.way << '\t' << out.id.value << '\t'
       << allowed << '\t' << restricted << '\t' << simple << '\n';
}

// Count both orientations at each endpoint, including non-drivable opposing
// edges. No other incident edge or hierarchy transition belongs to this DAG.
void check_component(GraphReader& reader, const Arms& arms, const cost_ptr_t& car) {
  std::map<uint64_t, GraphId> nodes;
  std::map<uint64_t, unsigned> degree;
  auto bind_node = [&](uint64_t osm, GraphId graph) {
    auto it = nodes.emplace(osm, graph).first;
    require(it->second == graph, "split synthetic junction");
    ++degree[osm];
  };
  for (const auto& arm : arms) {
    if (arm.way < base_id)
      continue;
    auto [start, end] = reader.GetDirectedEdgeNodes(arm.tile, arm.edge);
    require_arm(start.is_valid() && start.tile_base() == arm.id.tile_base(), arm, "bad start for");
    const auto* node = arm.tile->node(start);
    require_arm(arm.id.id() >= node->edge_index() &&
                    arm.id.id() - node->edge_index() < node->edge_count(), arm, "disconnected");
    bind_node(arm.start, start);
    bind_node(arm.end, end);
  }
  for (const auto& [osm, id] : nodes) {
    for (const auto& [other, graph] : nodes)
      require(osm == other || id != graph, "aliased synthetic junction");
    auto tile = reader.GetGraphTile(id);
    require(tile != nullptr, "missing synthetic node tile");
    const auto* node = tile->node(id);
    require(car->Allowed(node) && node->edge_count() == degree.at(osm) &&
                node->transition_count() == 0, "unexpected synthetic junction access or degree");
  }
}

// Explore every reachable prefix, including any erroneously permitted exit.
// The relation only grades observations. Never append a rejected candidate.
bool expand(GraphReader& reader, const Arms& arms, const cost_ptr_t& car, const Arm& last,
            const std::string& path, std::vector<EdgeLabel>& history, unsigned& count) {
  bool matches = true;
  for (const auto& out : arms) {
    if (last.end != out.start)
      continue;
    const auto* node = out.tile->node(last.edge->endnode());
    const auto d = evaluate(history, out, node, car);
    const bool expected = path == "11,13" && out.way == base_id + 14;
    const bool ok = history_agrees(expected, d);
    const bool stored = !out.tile->GetComplexRestrictions(true, out.id, kAutoAccess).empty();
    std::cout << path << '\t';
    for (const auto& label : history)
      std::cout << label.edgeid().value << ',';
    std::cout << out.id.value << '\t' << out.way << '\t' << d.allowed << '\t' << d.restricted
              << '\t' << d.simple << '\t' << stored << '\t' << expected << '\t' << ok << std::endl;
    ++count;
    matches &= ok;
    if (!d.allowed || d.restricted)
      continue;

    const auto& pred = history.back();
    uint8_t flow = 0;
    auto getter = [&reader]() { return LimitedGraphReader(reader); };
    const auto cost = pred.cost() + car->TransitionCost(out.edge, node, pred, out.tile, getter,
                                                       d.destonly) +
                      car->EdgeCost(out.edge, out.id, out.tile, TimeInfo::invalid(), flow);
    const auto distance = pred.path_distance() + out.edge->length();
    const auto turn = car->TurnType(pred.opp_local_idx(), node, out.edge);
    history.emplace_back(history.size() - 1, out.id, out.edge, cost, cost.cost,
                         sif::TravelMode::kDrive, distance, d.idx, true,
                         (flow & kDefaultFlowMask) != 0, turn, 0, d.destonly,
                         (out.edge->forwardaccess() & kTruckAccess) != 0, d.mask);
    matches &= expand(reader, arms, car, out, path + "," + std::to_string(out.way - base_id),
                      history, count);
    history.pop_back();
  }
  return matches;
}

void probe(const char* config, uint64_t stamp) {
  boost::property_tree::ptree json, local;
  boost::property_tree::read_json(config, json);
  local.put("tile_dir", json.get<std::string>("mjolnir.tile_dir"));
  require(!local.get<std::string>("tile_dir").empty(), "missing tile directory");
  GraphReader reader(local);
  const auto arms = find_arms(reader, stamp);
  auto car = default_auto();
  for (const auto& arm : arms)
    check_arm(arm, car);

  const auto node_id = arms[0].edge->endnode();
  require(arms[1].edge->endnode() == node_id && arms[2].id.tile_base() == node_id.tile_base() &&
              arms[3].id.tile_base() == node_id.tile_base(), "different junctions or levels");
  const auto* node = arms[2].tile->node(node_id);
  require(car->Allowed(node), "junction disallows auto access");
  std::ostringstream rows;
  rows << "from_way\tfrom_graph_id\tto_way\tto_graph_id\tallowed\trestricted\tsimple_bit\n";
  for (auto j : {2, 3}) {
    const auto& out = arms[j];
    require(out.id.id() >= node->edge_index() &&
                out.id.id() - node->edge_index() < node->edge_count(), "disconnected exit");
    for (auto i : {0, 1})
      observe(arms[i], out, node, car, rows);
  }
  std::cout << rows.str() << std::flush;
  check_component(reader, arms, car);
  std::cout << "history_offsets\tgraph_ids_including_candidate\tcandidate_way\tallowed\t"
               "restricted\tsimple_bit\tstored_auto_complex\texpected_restricted\tmatch\n";
  bool matches = true;
  unsigned count = 0;
  for (const auto& entry : arms) {
    if (entry.way != base_id + 11 && entry.way != base_id + 12 && entry.way != base_id + 13)
      continue;
    std::vector<EdgeLabel> history{origin(entry, car)};
    matches &= expand(reader, arms, car, entry, std::to_string(entry.way - base_id), history, count);
  }
  require(std::cout.good(), "output failed");
  require(matches && count == 16, "synthetic history decisions diverged from the source relation");
}
} // namespace

int main(int argc, char** argv) try {
  require(argc == 3, "usage: probe valhalla.json decimal_tile_stamp");
  probe(argv[1], stamp_from(argv[2]));
  return 0;
} catch (const std::exception& e) {
  std::cerr << "turn probe: " << e.what() << '\n';
  return 1;
}
