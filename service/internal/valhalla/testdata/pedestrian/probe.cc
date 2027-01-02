// #276, offline Göteborg fixture. No location correlation or routing.
#include <valhalla/baldr/graphreader.h>
#include <valhalla/sif/pedestriancost.h>
#include <rapidjson/document.h>
#include <boost/property_tree/json_parser.hpp>

#include <algorithm>
#include <array>
#include <charconv>
#include <cmath>
#include <iomanip>
#include <iostream>
#include <numbers>
#include <stdexcept>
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

// Integer tenths of a microdegree. Restore native precision, never round a
// request or a graph node to the coarser edge grid.
struct Point {
  int64_t lat, lon;
  bool operator==(const Point&) const = default;
};

Point coordinate(const midgard::PointLL& p) {
  return {std::llround(p.lat() * 1e7), std::llround(p.lng() * 1e7)};
}

constexpr uint64_t way = 1204688092;
constexpr uint64_t osm[] = {11165165724, 11165165723, 11165165722,
                            11165165721, 11165165720, 11165165681};
constexpr Point source[] = {{576982765, 119505199}, {576982933, 119506272}, {576984732, 119505581},
                            {576984671, 119504978}, {576985875, 119504495}, {576985763, 119503316}};
// #625 junctionRoute. Its tagged test checks the independent reverse response.
constexpr Point route[] = {{576982770, 119505200}, {576982930, 119506270}, {576984730, 119505580},
                           {576984670, 119504980}, {576985880, 119504490}, {576985760, 119503320}};
constexpr Point requests[] = {source[0], {576985720, 119503120}};

constexpr bool contains(Point a, Point b, Point p) {
  return a != b && std::min(a.lat, b.lat) <= p.lat && p.lat <= std::max(a.lat, b.lat) &&
         std::min(a.lon, b.lon) <= p.lon && p.lon <= std::max(a.lon, b.lon) &&
         (p.lat - a.lat) * (b.lon - a.lon) == (p.lon - a.lon) * (b.lat - a.lat);
}
static_assert(contains(source[0], source[1], requests[0]));
static_assert(!contains(route[0], route[1], requests[0]));
static_assert(!contains(route[1], route[1], route[1]));
static_assert(contains({0, 0}, {2, 2}, {1, 1}) && !contains({0, 0}, {2, 2}, {1, 2}));

double metres(Point a, Point b) {
  // Match #625 metresFrom for a single point. Subtract on the integer grid.
  double scale = std::cos(a.lat / 1e7 * std::numbers::pi / 180);
  return std::hypot(a.lat - b.lat, (a.lon - b.lon) * scale) * (111320.0 / 1e7);
}

struct Arm {
  int first, last;
  GraphId id{};
  graph_tile_ptr tile{};
  const DirectedEdge* edge = nullptr;
  std::vector<Point> shape;
};
using Arms = std::array<Arm, 4>;

Arms scan(GraphReader& reader, uint64_t stamp) {
  Arms arms{{{0, 1}, {1, 5}, {5, 1}, {1, 0}}};
  const auto bases = reader.GetTileSet();
  require(!bases.empty() && bases.size() <= 64, "unexpected fixture tile count");
  size_t remaining = 500000;
  unsigned nodes[2]{}, spans[2]{};
  for (const auto& base : bases) {
    auto tile = reader.GetGraphTile(base);
    require(tile && tile->id() == base && tile->header()->dataset_id() == stamp,
            "missing or mismatched fixture tile");
    for (size_t i = 0; i < tile->header()->nodecount(); ++i) {
      auto p = coordinate(tile->get_node_ll(base + i));
      for (int k : {0, 1})
        nodes[k] += p == requests[k];
    }
    const auto edges = tile->GetDirectedEdges();
    require(edges.size() <= remaining, "fixture exceeds directed edge limit");
    remaining -= edges.size();
    for (size_t i = 0; i < edges.size(); ++i) {
      const auto* edge = &edges[i];
      if (edge->is_shortcut())
        continue;
      const auto info = tile->edgeinfo(edge);
      const auto& shape = info.shape();
      for (size_t j = 1; j < shape.size(); ++j)
        for (int k : {0, 1})
          spans[k] += contains(coordinate(shape[j-1]), coordinate(shape[j]), requests[k]);
      if (info.wayid() != way)
        continue;
      auto ids = info.osm_node_ids();
      require(ids.size() == 2, "expected graph endpoint IDs");
      if (!edge->forward())
        std::reverse(ids.begin(), ids.end());
      for (auto& arm : arms) {
        if (ids.front() != osm[arm.first] || ids.back() != osm[arm.last])
          continue;
        require(!arm.edge, "ambiguous footway arm");
        arm.edge = edge;
        arm.id = base + i;
        arm.tile = tile;
        for (const auto& p : shape)
          arm.shape.push_back(coordinate(p));
        if (!edge->forward())
          std::reverse(arm.shape.begin(), arm.shape.end());
        require(arm.shape.size() == size_t(std::abs(arm.last-arm.first)+1), "changed shape size");
      }
    }
  }
  for (int k : {0, 1})
    std::cout << "request " << k << " exact graph nodes " << nodes[k]
              << " directed moving spans containing request " << spans[k] << '\n';
  require(nodes[0] && !nodes[1] && !spans[0] && !spans[1], "revisit approach evidence");
  for (const auto& arm : arms)
    require(arm.edge, "missing directed footway arm");
  return arms;
}

cost_ptr_t pedestrian() {
  rapidjson::Document request;
  request.Parse(R"({"costing_options":{"pedestrian":{}}})");
  Costing options;
  google::protobuf::RepeatedPtrField<CodedDescription> warnings;
  ParsePedestrianCostOptions(request, "/costing_options/pedestrian", &options, warnings);
  require(warnings.empty(), "unexpected pedestrian costing warning");
  return CreatePedestrianCost(options);
}

void inspect(const Arm& a, const Arm& opposite, GraphReader& reader, const cost_ptr_t& foot) {
  require(reader.GetOpposingEdgeId(a.id) == opposite.id &&
              std::equal(a.shape.begin(), a.shape.end(), opposite.shape.rbegin()),
          "opposing edge or geometry mismatch");
  auto start = opposite.edge->endnode();
  require(start.tile_base() == a.id.tile_base(), "wrong starting tile");
  auto node = a.tile->node(start);
  require(a.id.id() >= node->edge_index() && a.id.id()-node->edge_index() < node->edge_count(),
          "edge not incident on start");
  auto ll = coordinate(a.tile->get_node_ll(start));
  std::cout << "way " << way << " OSM " << osm[a.first] << " -> " << osm[a.last]
            << " graph " << start.value << " -> " << a.edge->endnode().value
            << " edge " << a.id.value << " node E7 " << ll.lat << ',' << ll.lon
            << " node allowed " << foot->Allowed(node) << " edge allowed " << foot->Allowed(a.edge, a.tile)
            << " accessible " << foot->IsAccessible(a.edge) << '\n';
  require(ll == source[a.first] && foot->Allowed(node) && (node->access() & kPedestrianAccess),
          "changed graph node or pedestrian access");
  auto e = a.edge;
  require(e->use() == Use::kFootway && foot->Allowed(e, a.tile) && foot->IsAccessible(e) &&
              (e->forwardaccess() & kPedestrianAccess) && !e->destonly() &&
              !(e->access_restriction() & kPedestrianAccess) && !e->part_of_complex_restriction() &&
              !e->start_restriction() && !e->end_restriction(), "unexpected footway access/history");
  for (size_t j = 0; j < a.shape.size(); ++j) {
    int i = a.first + (a.first < a.last ? int(j) : -int(j));
    auto p = a.shape[j];
    std::cout << "index " << i << " tile E7 " << p.lat << ',' << p.lon
              << " route E7 " << route[i].lat << ',' << route[i].lon
              << " exact " << (p == route[i]) << " route-tile m " << metres(route[i], p)
              << " PBF-tile m " << metres(source[i], p) << '\n';
    if (i == 0 || i == 5) {
      auto q = requests[i == 5];
      std::cout << "request-route m " << metres(q, route[i]) << " request-node m " << metres(q, source[i])
                << " request-tile m " << metres(q, p) << '\n';
    }
    require(!j || p != a.shape[j-1], "stationary span");
    // Independent prediction from OSMWayNodeShape::latlng and encode7.
    // The junction latitude is just below the half step after binary conversion.
    Point expected = i == 0 ? Point{576982760, 119505200} : route[i];
    require(p == expected, "changed native edge geometry");
  }
}

void expand(const Arm& in, const Arm& out, const cost_ptr_t& foot) {
  auto junction = in.edge->endnode();
  require(in.shape.back() == out.shape.front(), "disconnected edge shapes");
  uint8_t flow = 0;
  auto cost = foot->EdgeCost(in.edge, in.id, in.tile, TimeInfo::invalid(), flow);
  require(std::isfinite(cost.secs) && cost.secs > 0 && std::isfinite(cost.cost) && cost.cost > 0,
          "invalid pedestrian edge cost");
  uint8_t next_flow = 0;
  auto next = foot->EdgeCost(out.edge, out.id, out.tile, TimeInfo::invalid(), next_flow);
  require(std::isfinite(next.secs) && next.secs > 0 && std::isfinite(next.cost) && next.cost > 0,
          "invalid second pedestrian edge cost");
  std::cout << "edge seconds " << cost.secs << " + " << next.secs
            << " edge costs " << cost.cost << " + " << next.cost << '\n';
  bool destonly = false;
  auto mask = foot->GetExemptedAccessRestrictions(in.edge, in.tile, in.id, 0, 0, &destonly);
  EdgeLabel origin(kInvalidLabel, in.id, in.edge, cost, cost.cost, sif::TravelMode::kPedestrian,
                   in.edge->length(), kInvalidRestriction, !foot->IsClosed(in.edge, in.tile),
                   (flow & kDefaultFlowMask) != 0, InternalTurn::kNoTurn, 0, destonly,
                   (in.edge->forwardaccess() & kTruckAccess) != 0, mask);
  origin.set_origin();
  const std::vector<EdgeLabel> history{origin};
  const auto& pred = history.front();
  uint8_t idx = kInvalidRestriction;
  auto tz = out.tile->node(junction)->timezone();
  mask = pred.destonly_access_restr_mask();
  destonly = false;
  bool allowed = foot->Allowed(out.edge, pred, out.tile, out.id, 0, tz, idx, mask, &destonly);
  bool restricted = foot->Restricted(out.edge, pred, history, out.tile, out.id, true, nullptr, 0, tz);
  std::cout << "via " << osm[1] << " edges " << in.id.value << " -> " << out.id.value
            << " allowed " << allowed << " restricted " << restricted << '\n';
  require(allowed && !restricted, "unexpected pedestrian expansion");
}

void probe(const char* config, uint64_t stamp) {
  boost::property_tree::ptree json, local;
  boost::property_tree::read_json(config, json);
  local.put("tile_dir", json.get<std::string>("mjolnir.tile_dir"));
  require(!local.get<std::string>("tile_dir").empty(), "missing tile directory");
  GraphReader reader(local);
  auto arms = scan(reader, stamp);
  auto foot = pedestrian();
  require(arms[0].edge->endnode() == arms[2].edge->endnode(), "different middle graph nodes");
  for (int i : {0, 1, 2, 3})
    inspect(arms[i], arms[3-i], reader, foot);
  expand(arms[0], arms[1], foot);
  expand(arms[2], arms[3], foot);
  std::cout << std::flush;
  require(std::cout.good(), "output failed");
}
} // namespace

int main(int argc, char** argv) try {
  require(argc == 3, "usage: pedestrian valhalla.json decimal_tile_stamp");
  std::string_view text(argv[2]);
  uint64_t stamp = 0;
  auto end = text.data() + text.size();
  auto result = std::from_chars(text.data(), end, stamp);
  require(result.ec == std::errc{} && result.ptr == end && stamp, "invalid stamp");
  std::cout << std::fixed << std::setprecision(6);
  probe(argv[1], stamp);
  return 0;
} catch (const std::exception& e) {
  std::cerr << "pedestrian probe: " << e.what() << '\n';
  return 1;
}
