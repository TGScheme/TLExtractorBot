-- name: GetPackageLayer :one
SELECT layer FROM package_layers WHERE package_name = @package_name;

-- name: SetPackageLayer :exec
INSERT INTO package_layers (package_name, layer) VALUES (@package_name, @layer)
ON CONFLICT (package_name) DO UPDATE SET layer = EXCLUDED.layer, updated_at = NOW();
