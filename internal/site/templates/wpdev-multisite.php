<?php
/**
 * wpdev overwrites this file, so don't edit it. WordPress gives new subsites http
 * links, which don't work on ddev's other ports, so we switch them to https.
 */

add_action('wp_initialize_site', function ($site) {
	foreach (['home', 'siteurl'] as $option) {
		$url = (string) get_blog_option($site->blog_id, $option);
		$host = (string) wp_parse_url($url, PHP_URL_HOST);
		if (substr($host, -10) === '.ddev.site') {
			update_blog_option($site->blog_id, $option, set_url_scheme($url, 'https'));
		}
	}
}, 100);
