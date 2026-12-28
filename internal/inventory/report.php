global $wp_version;
require_once ABSPATH . 'wp-admin/includes/plugin.php';
$report = ['php_cli'=>PHP_VERSION,'php_binary'=>PHP_BINARY,'php_web'=>null,'components'=>[]];
$web = get_option('wp_fleet_web_php');
if (is_array($web) && isset($web['version'], $web['at']) && is_string($web['version']) && is_numeric($web['at'])) {
    $report['php_web'] = ['version'=>$web['version'],'at'=>(int)$web['at']];
}
$core = get_site_transient('update_core');
$plugins = get_site_transient('update_plugins');
$themes = get_site_transient('update_themes');
$report['checked'] = ['core'=>(int)($core->last_checked ?? 0),'plugins'=>(int)($plugins->last_checked ?? 0),'themes'=>(int)($themes->last_checked ?? 0)];
$next = null;
foreach (($core->updates ?? []) as $u) {
    if (($u->response ?? '')==='upgrade') { $next=$u->current; break; }
}
$report['components'][]=['type'=>'core','slug'=>'wordpress','version'=>$wp_version,'available'=>$next];
foreach(get_plugins() as $file=>$p){
    $u=$plugins->response[$file] ?? null;
    $report['components'][]=['type'=>'plugin','slug'=>$u->slug ?? (dirname($file)==='.' ? basename($file,'.php') : dirname($file)), 'version'=>$p['Version'],'available'=>$u->new_version ?? null];
}
foreach(wp_get_themes() as $slug=>$theme){
    $report['components'][]=['type'=>'theme','slug'=>$slug,'version'=>$theme->get('Version'),'available'=>$themes->response[$slug]['new_version'] ?? null];
}
echo wp_json_encode($report);
