[out:json][timeout:60][bbox:57.6960,11.9470,57.7140,11.9880];
(
  way[highway];
  way[building];
  way[leisure~"^(park|garden|playground)$"];
  way[landuse~"^(grass|forest|recreation_ground)$"];
  way[waterway~"^(river|canal|stream|drain|ditch)$"];
  nwr[natural="water"];
  nwr[waterway="riverbank"];
  nwr[landuse~"^(reservoir|basin)$"];
);
out geom;
