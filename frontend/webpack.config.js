const path = require('path');
const TsconfigPathsPlugin = require('tsconfig-paths-webpack-plugin');
const CircularDependencyPlugin = require('circular-dependency-plugin')

module.exports = {
	mode: 'development', // overridden by CLI flag on prod build
	entry: './main.tsx',
	plugins: [
		new CircularDependencyPlugin({
			exclude: /node_modules/,
			failOnError: true,
		}),
	],
	module: {
		rules: [
			{
				test: /\.tsx?$/,
				use: 'ts-loader',
				exclude: /node_modules/
			},
			{
			  test: /\.svg$/,
			  use: ['@svgr/webpack'],
			}
		]
	},
	optimization: {
		// defaults: with prod -> true, with dev -> false
		// minify: false
	},
	performance: {
		hints: false
	},
	resolve: {
		extensions: [ '.tsx', '.ts', '.js' ],
		plugins: [new TsconfigPathsPlugin({ /*configFile: "./path/to/tsconfig.json" */ })]
	},
	output: {
		filename: 'build.js',
		library: 'main',
		path: path.resolve(__dirname, '../public')
	}
};
