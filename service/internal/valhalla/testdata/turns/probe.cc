// Offline #300 fixture only. See README.md for source pins and limits.
#include <valhalla/baldr/graphreader.h>
#include <valhalla/sif/autocost.h>
#include <rapidjson/document.h>
#include <boost/property_tree/json_parser.hpp>

#include <algorithm>
#include <array>
#include <charconv>
#include <iostream>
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

using Arms = std::array<Arm, 4>;

Arms find_arms(GraphReader& reader, uint64_t stamp) {
  // 1773701550 is a footway crossing on the second approach.
  Arms arms{{{1298044815, 11268027481, via}, {1157945285, 1773701550, via},
             {220168920, via, 25599379}, {28638795, via, 1759742085}}};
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
        if (nodes.front() != arm.start || nodes.back() != arm.end)
          continue;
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
  require(!edge->part_of_complex_restriction() && !edge->start_restriction() &&
              !edge->end_restriction() && !(edge->access_restriction() & kAutoAccess),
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

void observe(const Arm& in, const Arm& out, const NodeInfo* junction, const cost_ptr_t& car,
             std::ostream& rows) {
  const std::vector<EdgeLabel> history{origin(in, car)};
  const auto& pred = history.front();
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
  require(agrees(in.way == 1298044815 && out.way == 220168920, allowed, restricted, simple),
          "unexpected direct turn decision or restriction bit");
  rows << in.way << '\t' << in.id.value << '\t' << out.way << '\t' << out.id.value << '\t'
       << allowed << '\t' << restricted << '\t' << simple << '\n';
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
  require(std::cout.good(), "output failed");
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
