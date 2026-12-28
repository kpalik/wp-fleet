<?php
// Synthetic release service for the network-isolated WordPress lab only.
defined('ABSPATH') || exit;
add_filter('plugins_api', static function ($reply, $action, $args) {
    if ($action !== 'plugin_information' || ($args->slug ?? '') !== 'fleet-fixture') return $reply;
    $url = 'https://downloads.wordpress.org/plugin/fleet-fixture.1.1.0.zip';
    return (object)['name'=>'Fleet Fixture','slug'=>'fleet-fixture','version'=>'1.1.0',
        'requires'=>'6.0','requires_php'=>'8.0','download_link'=>$url,'versions'=>['1.1.0'=>$url]];
},10,3);
add_filter('pre_site_transient_update_plugins', static function ($value) {
    $file = 'fleet-fixture/fleet-fixture.php';
    $target = 'https://downloads.wordpress.org/plugin/fleet-fixture.1.1.0.zip';
    $data = (object) ['last_checked' => time(), 'checked' => [], 'response' => [], 'no_update'=>[], 'translations'=>[]];
    if (str_contains(file_get_contents(WP_PLUGIN_DIR . '/' . $file), 'Version: 1.0.0')) {
        $data->checked[$file] = '1.0.0';
        $data->response[$file] = (object)['id'=>'w.org/plugins/fleet-fixture', 'slug'=>'fleet-fixture','plugin'=>$file,'new_version'=>'1.1.0','url'=>'https://example.invalid','package'=>$target, 'requires_php'=>'8.0','requires'=>'6.0','tested'=>'7.2'];
    }
    return $data;
});
add_filter('upgrader_pre_download', static function ($reply,$package) {
    if ($package === 'https://downloads.wordpress.org/plugin/fleet-fixture.1.1.0.zip') return '/tmp/fleet-fixture.zip';
    return $reply;
},10,2);
// Keep explicit update checks inside the lab.
add_filter('pre_http_request',static function($reply,$args,$url){
    if (parse_url($url, PHP_URL_HOST)!=='api.wordpress.org') return $reply;
    return ['headers'=>[], 'response'=>['code'=>200,'message'=>'OK'], 'cookies'=>[],
        'body'=>wp_json_encode(['offers'=>[], 'plugins'=>[], 'themes'=>[], 'translations'=>[], 'no_update'=>[]])];
},10,3);
