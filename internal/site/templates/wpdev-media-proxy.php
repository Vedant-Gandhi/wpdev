<?php
/**
 * wpdev overwrites this file, so don't edit it. Uploads missing from this site are
 * redirected to the proxy URL, while files you already have are served as usual.
 */

if (!defined('WPDEV_MEDIA_PROXY_URL')) {
	define('WPDEV_MEDIA_PROXY_URL', esc_url_raw('{{PROXY_URL}}'));
}

// wp_safe_redirect() only leaves the site for hosts that we allow here.
add_filter('allowed_redirect_hosts', function ($hosts) {
	$proxy_host = wp_parse_url(WPDEV_MEDIA_PROXY_URL, PHP_URL_HOST);
	if (is_string($proxy_host) && $proxy_host !== '') {
		$hosts[] = $proxy_host;
	}
	return $hosts;
});

add_action('template_redirect', function () {
	if (!is_404()) {
		return;
	}

	$request_uri = isset($_SERVER['REQUEST_URI']) ? (string) $_SERVER['REQUEST_URI'] : '';
	$path = wp_parse_url($request_uri, PHP_URL_PATH);
	if (!is_string($path) || $path === '') {
		return;
	}
	$path = rawurldecode($path);

	// Subdirectory networks put the site's name in front of the path.
	if (!preg_match('#^(?:/[_0-9a-zA-Z-]+)?(/wp-content/uploads/[A-Za-z0-9/_\-.]+)$#', $path, $matches)) {
		return;
	}
	$path = $matches[1];

	// Only plain upload paths are allowed into the redirect target.
	if (strpos($path, '..') !== false || strpos($path, "\0") !== false) {
		return;
	}

	$relative = substr($path, strlen('/wp-content/uploads'));

	if (file_exists(wp_normalize_path(WP_CONTENT_DIR . '/uploads' . $relative))) {
		return;
	}

	$target = esc_url_raw(WPDEV_MEDIA_PROXY_URL . '/wp-content/uploads' . $relative);
	if ($target === '') {
		return;
	}

	wp_safe_redirect($target, 302);
	exit;
});