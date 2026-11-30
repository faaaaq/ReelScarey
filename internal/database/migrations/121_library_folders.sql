-- The General settings page no longer owns movie and series folders: every
-- library folder now lives in organization_config.libraries. Materialize the
-- legacy defaults once so an install that never saved library rules keeps the
-- exact folders it already used.
UPDATE organization_config
SET libraries = json_array(
    json_object('key','movies','name','Movies','folder',(SELECT movie_folder FROM settings WHERE id=1),'content','movie','preset','legacy','movie_template','','series_template','','episode_template',''),
    json_object('key','tv','name','TV Shows','folder',(SELECT series_folder FROM settings WHERE id=1),'content','series','preset','legacy','movie_template','','series_template','','episode_template',''),
    json_object('key','anime','name','Anime','folder','Anime','content','mixed','preset','legacy','movie_template','','series_template','','episode_template','')
)
WHERE libraries = '[]' OR libraries = '';
