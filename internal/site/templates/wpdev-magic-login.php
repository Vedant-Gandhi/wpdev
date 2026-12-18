<?php
/**
 * wpdev overwrites this file, so don't edit it. It powers one-time login links and
 * only runs on *.ddev.site hosts, which keeps it harmless if it's ever shipped.
 */

if (!defined('WPDEV_MAGIC_LOGIN_QUERY_VAR')) {
	define('WPDEV_MAGIC_LOGIN_QUERY_VAR', 'wpdev_login_token');
}

add_action('init', function () {
	// HTTP_HOST can include a port, so we compare just the hostname.
	$http_host = isset($_SERVER['HTTP_HOST']) ? (string) $_SERVER['HTTP_HOST'] : '';
	$host = strtolower((string) wp_parse_url('http://' . $http_host, PHP_URL_HOST));
	if (substr($host, -10) !== '.ddev.site') {
		return;
	}

	if (empty($_GET[WPDEV_MAGIC_LOGIN_QUERY_VAR])) {
		return;
	}

	$token = sanitize_text_field(wp_unslash($_GET[WPDEV_MAGIC_LOGIN_QUERY_VAR]));
	// Must match the 48 hex characters that wpdev generates.
	if (!preg_match('/^[a-f0-9]{48}$/', $token)) {
		return;
	}

	$key = 'wpdev_login_' . $token;
	$data = get_transient($key);

	// Delete it straight away, so that a link can never be used twice.
	delete_transient($key);

	if (!is_array($data) || empty($data['user_id'])) {
		wp_die(
			esc_html__('This login link is invalid or has expired.'),
			esc_html__('Login link expired'),
			['response' => 403]
		);
	}

	$user = get_user_by('id', (int) $data['user_id']);
	if (!$user) {
		wp_die(
			esc_html__('This login link is invalid.'),
			esc_html__('Login link invalid'),
			['response' => 403]
		);
	}

	wp_clear_auth_cookie();
	wp_set_current_user($user->ID);
	wp_set_auth_cookie($user->ID, true);
	do_action('wp_login', $user->user_login, $user);

	wp_safe_redirect(admin_url());
	exit;
});