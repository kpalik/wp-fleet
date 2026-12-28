<?php
/**
 * Plugin Name: WP Fleet – wersja PHP WWW
 * Description: Records the last web PHP runtime locally. No public endpoint.
 */
defined('ABSPATH') || exit;
if (PHP_SAPI === 'cli' || PHP_SAPI === 'phpdbg' || defined('WP_CLI')) {
    return;
}
add_action('init', static function () {
    $last = get_option('wp_fleet_web_php', []);
    if (($last['version'] ?? '') !== PHP_VERSION || (int)($last['at'] ?? 0) < time() - 3600) {
        update_option('wp_fleet_web_php', ['version' => PHP_VERSION, 'at' => time()], false);
    }
});
