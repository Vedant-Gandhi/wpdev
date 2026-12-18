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

	if (strpos($path, '/wp-content/uploads/') !== 0) {
		return;
	}

	// Only plain upload paths are allowed into the redirect target.
	if (
		strpos($path, '..') !== false ||
		strpos($path, "\0") !== false ||
		!preg_match('#^/wp-content/uploads/[A-Za-z0-9/_\-.]+$#', $path)
	) {
		return;
	}

	$relative = substr($path, strlen('/wp-content/uploads'));

	$upload_dir = wp_get_upload_dir();
	if (!empty($upload_dir['basedir'])) {
		$basedir_normalized = wp_normalize_path($upload_dir['basedir']);
		$local_path = wp_normalize_path($upload_dir['basedir'] . $relative);
		if (strpos($local_path, $basedir_normalized . '/') !== 0) {
			return;
		}
		if (file_exists($local_path)) {
			return;
		}
	}

	$target = esc_url_raw(WPDEV_MEDIA_PROXY_URL . '/wp-content/uploads' . $relative);
	if ($target === '') {
		return;
	}

	wp_safe_redirect($target, 302);
	exit;
});