-- Run in paletica_stats only. Counts are derived from retained events.
SET TIME ZONE 'UTC';

WITH firsts AS (
  SELECT player_id, min(at)::date AS first_day FROM events GROUP BY player_id
)
SELECT e.at::date AS day,
       count(DISTINCT e.player_id) AS active,
       count(DISTINCT e.player_id) FILTER (WHERE f.first_day = e.at::date) AS new
FROM events e JOIN firsts f USING (player_id)
GROUP BY 1 ORDER BY 1;

WITH solved AS (
  SELECT player_id, level_id
  FROM events WHERE type = 'level_check' AND stars > 0
  GROUP BY player_id, level_id
  HAVING count(DISTINCT coalesce(part_id, '')) >= max(parts)
)
SELECT p.player_id, count(s.level_id) AS levels_solved
FROM (SELECT DISTINCT player_id FROM events) p
LEFT JOIN solved s USING (player_id)
GROUP BY 1 ORDER BY 2 DESC;

WITH per_player AS (
  SELECT level, level_id, part_id, player_id,
         max(stars) AS best,
         count(*) FILTER (WHERE type = 'level_check' AND stars = 0 AND NOT replay) AS fails,
         count(*) FILTER (WHERE type = 'level_start' AND replay) AS replays
  FROM events WHERE type IN ('level_start', 'level_check')
  GROUP BY 1, 2, 3, 4
)
SELECT level, level_id, part_id,
       count(*) AS started,
       count(*) FILTER (WHERE best > 0) AS passed,
       count(*) FILTER (WHERE best = 1) AS stars_1,
       count(*) FILTER (WHERE best = 2) AS stars_2,
       count(*) FILTER (WHERE best = 3) AS stars_3,
       round(avg(fails), 2) AS avg_fails_before_pass,
       sum(replays) AS replays
FROM per_player
GROUP BY 1, 2, 3 ORDER BY 1, 3;

SELECT at::date AS day, type, stage, code, message,
       count(*) AS errors, count(DISTINCT player_id) AS players
FROM events WHERE type IN ('ad_error', 'level_error')
GROUP BY 1, 2, 3, 4, 5 ORDER BY 1 DESC, 6 DESC;
