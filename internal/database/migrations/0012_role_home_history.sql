-- SPDX-License-Identifier: GPL-3.0-or-later
--
-- Local role-home history used to correct the weekly-lazy 都市活力 field
-- (the server returns 0 or last week's leftover until the first spend after
-- Monday 05:00), plus the cached public 异环工坊 weight table for 空幕 scoring.
-- Both are cache-like local state; no credentials or game binaries live here.

CREATE TABLE role_home_history (
    id               INTEGER PRIMARY KEY,
    account_id       TEXT NOT NULL CHECK (length(account_id) BETWEEN 1 AND 64),
    role_id          TEXT NOT NULL CHECK (length(role_id) BETWEEN 1 AND 64),
    fetched_at       INTEGER NOT NULL,
    city_stamina     INTEGER NOT NULL CHECK (city_stamina >= 0),
    city_stamina_max INTEGER NOT NULL CHECK (city_stamina_max >= 0),
    day_value        INTEGER NOT NULL CHECK (day_value >= 0),
    assumed          INTEGER NOT NULL CHECK (assumed IN (0, 1))
) STRICT;

CREATE INDEX role_home_history_lookup ON role_home_history(account_id, role_id, fetched_at DESC, id DESC);

CREATE TABLE curtain_weight_cache (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    fetched_at INTEGER NOT NULL,
    body       TEXT NOT NULL
) STRICT;
